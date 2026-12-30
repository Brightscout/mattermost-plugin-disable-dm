// Package permissions decides who may message whom and who may post where. It only ever takes
// permissions away: callers rely on Mattermost to check native access first.
package permissions

import (
	"net/http"
	"slices"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/Brightscout/mattermost-plugin-disable-dm/server/policy"
)

// Directory provides trusted information from the Mattermost server.
type Directory interface {
	GetUser(userID string) (*model.User, *model.AppError)
	GetBot(botUserID string, includeDeleted bool) (*model.Bot, *model.AppError)
	GetPost(postID string) (*model.Post, *model.AppError)
	GetChannel(channelID string) (*model.Channel, *model.AppError)
	GetChannelMembers(channelID string, page, perPage int) (model.ChannelMembers, *model.AppError)
	HasPermissionToChannel(userID, channelID string, permission *model.Permission) bool
}

// PolicySource returns the current policy, or an error if it cannot be read.
type PolicySource interface {
	Current() (*policy.Document, error)
}

// Reason says why an action was denied.
type Reason string

const (
	ReasonNone        Reason = ""
	ReasonDirect      Reason = "direct_message"
	ReasonGroup       Reason = "group_message"
	ReasonRestricted  Reason = "restricted_member"
	ReasonReadOnly    Reason = "read_only"
	ReasonUnavailable Reason = "unavailable"
)

// Message is the explanation shown to the user.
func (r Reason) Message() string {
	switch r {
	case ReasonNone:
		return ""
	case ReasonDirect:
		return "You can only send direct messages to administrators and authorized members."
	case ReasonGroup:
		return "This group message includes members who are not allowed to message each other privately."
	case ReasonRestricted:
		return "You do not have permission to post messages in this channel."
	case ReasonReadOnly:
		return "You have read-only access to this channel."
	default:
		return "Your permissions could not be verified, so this was blocked. Try again, or contact an administrator."
	}
}

// Decision is the result of a permission check. Err is set when the check could not be completed,
// in which case the action is always denied.
type Decision struct {
	Reason Reason
	Err    error
}

// Allowed reports whether the action may go ahead.
func (d Decision) Allowed() bool { return d.Reason == ReasonNone }

var allow = Decision{}

func deny(r Reason) Decision { return Decision{Reason: r} }

func unavailable(err error) Decision { return Decision{Reason: ReasonUnavailable, Err: err} }

type class int

const (
	classRegular class = iota
	classService
	classPrivileged
	classAdmin
)

// Service evaluates permissions against the current policy.
type Service struct {
	dir    Directory
	policy PolicySource
}

// New returns a permission service.
func New(dir Directory, source PolicySource) *Service {
	return &Service{dir: dir, policy: source}
}

// IsSystemAdmin reports whether the user is an active System Admin.
func (s *Service) IsSystemAdmin(userID string) (bool, error) {
	user, appErr := s.dir.GetUser(userID)
	if appErr != nil {
		return false, appErr
	}
	return isActiveAdmin(user), nil
}

func isActiveAdmin(user *model.User) bool { return user.DeleteAt == 0 && user.IsSystemAdmin() }

// HasPrivilegedDMPermission reports whether the user has "Allow Member Direct Messages".
func (s *Service) HasPrivilegedDMPermission(userID string) (bool, error) {
	doc, err := s.policy.Current()
	if err != nil {
		return false, err
	}
	return doc.IsPrivileged(userID), nil
}

func (s *Service) classify(doc *policy.Document, userID string) (class, error) {
	user, appErr := s.dir.GetUser(userID)
	if appErr != nil {
		return classRegular, appErr
	}
	if isActiveAdmin(user) {
		return classAdmin, nil
	}
	if doc.IsPrivileged(userID) {
		return classPrivileged, nil
	}
	if !user.IsBot {
		return classRegular, nil
	}

	// A bot is as trusted as its owner, so a regular member cannot use one as a relay.
	bot, appErr := s.dir.GetBot(userID, true)
	if appErr != nil {
		return classRegular, appErr
	}
	if !model.IsValidId(bot.OwnerId) {
		return classService, nil // Owned by a plugin, whose ID is not a user ID.
	}
	owner, appErr := s.dir.GetUser(bot.OwnerId)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return classRegular, nil
		}
		return classRegular, appErr
	}
	if owner.IsSystemAdmin() || doc.IsPrivileged(owner.Id) {
		return classService, nil
	}
	return classRegular, nil
}

// CanSendDirectMessage evaluates a direct message between two users.
func (s *Service) CanSendDirectMessage(senderID, recipientID string) Decision {
	doc, err := s.policy.Current()
	if err != nil {
		return s.withoutPolicy(senderID, err)
	}
	return s.direct(doc, senderID, recipientID)
}

func (s *Service) direct(doc *policy.Document, senderID, recipientID string) Decision {
	if !doc.Settings.Enabled || !doc.Settings.RestrictMemberDMs || senderID == recipientID {
		return allow
	}
	for _, id := range []string{senderID, recipientID} {
		c, err := s.classify(doc, id)
		if err != nil {
			return unavailable(err)
		}
		if c != classRegular {
			return allow
		}
	}
	return deny(ReasonDirect)
}

// CanSendGroupMessage evaluates a group message. It is denied to everyone but administrators when
// two or more participants are regular members.
func (s *Service) CanSendGroupMessage(senderID string, participantIDs []string) Decision {
	doc, err := s.policy.Current()
	if err != nil {
		return s.withoutPolicy(senderID, err)
	}
	return s.group(doc, senderID, participantIDs)
}

func (s *Service) group(doc *policy.Document, senderID string, participantIDs []string) Decision {
	if !doc.Settings.Enabled || !doc.Settings.RestrictGroupMessages {
		return allow
	}
	sender, err := s.classify(doc, senderID)
	if err != nil {
		return unavailable(err)
	}
	if sender == classAdmin {
		return allow
	}
	ids := append([]string{senderID}, participantIDs...)
	slices.Sort(ids)
	regular := 0
	for _, id := range slices.Compact(ids) {
		c, err := s.classify(doc, id)
		if err != nil {
			return unavailable(err)
		}
		if c == classRegular {
			regular++
		}
	}
	if regular >= 2 {
		return deny(ReasonGroup)
	}
	return allow
}

// CanPostInChannel evaluates posting in any kind of channel, including DMs and group messages.
func (s *Service) CanPostInChannel(userID, channelID string) Decision {
	doc, err := s.policy.Current()
	if err != nil {
		return s.withoutPolicy(userID, err)
	}
	if !doc.Settings.Enabled {
		return allow
	}
	channel, appErr := s.dir.GetChannel(channelID)
	if appErr != nil {
		return unavailable(appErr)
	}

	switch channel.Type {
	case model.ChannelTypeDirect:
		a, b := channel.GetBothUsersForDM()
		if a == "" {
			return unavailable(model.NewAppError("CanPostInChannel", "invalid_dm_name", nil, channelID, http.StatusInternalServerError))
		}
		if b == "" { // Notes to self.
			b = a
		}
		return s.directIn(doc, userID, a, b)
	case model.ChannelTypeGroup:
		if !doc.Settings.RestrictGroupMessages {
			return allow
		}
		members, appErr := s.dir.GetChannelMembers(channelID, 0, 100)
		if appErr != nil {
			return unavailable(appErr)
		}
		ids := make([]string, 0, len(members))
		for _, m := range members {
			ids = append(ids, m.UserId)
		}
		return s.group(doc, userID, ids)
	default:
		return s.channel(doc, userID, channelID)
	}
}

// directIn evaluates a DM channel. The author is normally one of its two participants. If not (a
// thread being moved in, for example), the participants decide unless the author is an admin.
func (s *Service) directIn(doc *policy.Document, userID, a, b string) Decision {
	switch userID {
	case a:
		return s.direct(doc, a, b)
	case b:
		return s.direct(doc, b, a)
	}
	if admin, err := s.IsSystemAdmin(userID); err != nil {
		return unavailable(err)
	} else if admin {
		return allow
	}
	return s.direct(doc, a, b)
}

func (s *Service) channel(doc *policy.Document, userID, channelID string) Decision {
	p := s.effectiveChannelPolicy(doc, channelID)
	reason := ReasonNone
	switch p.Mode {
	case policy.ModeRestrictedMembers:
		if p.IsRestricted(userID) {
			reason = ReasonRestricted
		}
	case policy.ModeReadOnly:
		if !p.IsAuthorized(userID) {
			reason = ReasonReadOnly
		}
	}
	if reason == ReasonNone {
		return allow
	}
	// Admins are exempt. Looking the role up only when it matters keeps ordinary posts fast.
	admin, err := s.IsSystemAdmin(userID)
	if err != nil {
		return unavailable(err)
	}
	if admin {
		return allow
	}
	return deny(reason)
}

// withoutPolicy decides when the policy cannot be read: only administrators may act.
func (s *Service) withoutPolicy(userID string, cause error) Decision {
	if admin, err := s.IsSystemAdmin(userID); err == nil && admin {
		return allow
	}
	return unavailable(cause)
}

func (s *Service) effectiveChannelPolicy(doc *policy.Document, channelID string) policy.ChannelPolicy {
	p := doc.Channel(channelID)
	if !doc.Settings.Enabled ||
		(p.Mode == policy.ModeRestrictedMembers && !doc.Settings.RestrictChannelPosting) ||
		(p.Mode == policy.ModeReadOnly && !doc.Settings.ReadOnlyChannels) {
		p.Mode = policy.ModeNormal
	}
	return p
}

// GetChannelPostingPolicy returns the policy in force for a channel, taking the plugin-wide
// switches into account.
func (s *Service) GetChannelPostingPolicy(channelID string) (policy.ChannelPolicy, error) {
	doc, err := s.policy.Current()
	if err != nil {
		return policy.ChannelPolicy{}, err
	}
	return s.effectiveChannelPolicy(doc, channelID), nil
}

// CanUpdatePost reports whether a user may edit an existing post under this plugin's policy.
func (s *Service) CanUpdatePost(userID, postID string) Decision {
	post, appErr := s.dir.GetPost(postID)
	if appErr != nil {
		return unavailable(appErr)
	}
	return s.CanPostInChannel(userID, post.ChannelId)
}

// EvaluateCreate checks a new post. Mattermost sets post.UserId from the session, webhook owner or
// plugin, never from what a client sent.
func (s *Service) EvaluateCreate(post *model.Post) Decision {
	if post.IsSystemMessage() && !CarriesChannelText(post.Type) {
		return allow // Joins, leaves and similar. Mattermost does not let clients create these.
	}
	return s.CanPostInChannel(post.UserId, post.ChannelId)
}

// EvaluateUpdate checks an edit made by actorID.
func (s *Service) EvaluateUpdate(actorID string, newPost, oldPost *model.Post) Decision {
	// A user who may not edit this post natively can only have triggered the update through a
	// button or menu on an integration's post, so the edit is the integration's own.
	if actorID != oldPost.UserId && newPost.IsPinned == oldPost.IsPinned &&
		!s.dir.HasPermissionToChannel(actorID, oldPost.ChannelId, model.PermissionEditOthersPosts) {
		actorID = oldPost.UserId
	}
	return s.CanPostInChannel(actorID, oldPost.ChannelId)
}

// CarriesChannelText reports whether a system message type announces text a member typed into a
// channel's name, header or purpose.
func CarriesChannelText(postType string) bool {
	return postType == model.PostTypeHeaderChange ||
		postType == model.PostTypePurposeChange ||
		postType == model.PostTypeDisplaynameChange
}

// EffectivePermissions summarizes a user's plugin permissions.
type EffectivePermissions struct {
	UserID        string `json:"userId"`
	IsSystemAdmin bool   `json:"isSystemAdmin"`
	// CanMessageMembers is true when the user may message any member privately.
	CanMessageMembers    bool     `json:"canMessageMembers"`
	RestrictedChannelIDs []string `json:"restrictedChannelIds"`
	AuthorizedChannelIDs []string `json:"authorizedChannelIds"`
}

// GetEffectiveUserPermissions summarizes a user's plugin permissions.
func (s *Service) GetEffectiveUserPermissions(userID string) (*EffectivePermissions, error) {
	doc, err := s.policy.Current()
	if err != nil {
		return nil, err
	}
	c, err := s.classify(doc, userID)
	if err != nil {
		return nil, err
	}
	out := &EffectivePermissions{
		UserID:               userID,
		IsSystemAdmin:        c == classAdmin,
		CanMessageMembers:    c != classRegular || !doc.Settings.Enabled || !doc.Settings.RestrictMemberDMs,
		RestrictedChannelIDs: []string{},
		AuthorizedChannelIDs: []string{},
	}
	for id := range doc.ChannelPolicies {
		switch p := s.effectiveChannelPolicy(doc, id); {
		case p.Mode == policy.ModeRestrictedMembers && p.IsRestricted(userID):
			out.RestrictedChannelIDs = append(out.RestrictedChannelIDs, id)
		case p.Mode == policy.ModeReadOnly && p.IsAuthorized(userID):
			out.AuthorizedChannelIDs = append(out.AuthorizedChannelIDs, id)
		}
	}
	slices.Sort(out.RestrictedChannelIDs)
	slices.Sort(out.AuthorizedChannelIDs)
	return out, nil
}
