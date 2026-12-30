// Package policy defines the stored permission policy and the rules for changing it.
package policy

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/mattermost/mattermost/server/public/model"
)

// SchemaVersion is the version of the stored document this build reads and writes.
const SchemaVersion = 1

// MaxListedIDs limits how many user IDs a single list may hold.
const MaxListedIDs = 50000

// Mode is a channel's posting mode.
type Mode string

const (
	ModeNormal            Mode = "normal"
	ModeRestrictedMembers Mode = "restricted_members"
	ModeReadOnly          Mode = "read_only"
)

// Valid reports whether m is a known mode.
func (m Mode) Valid() bool {
	return m == ModeNormal || m == ModeRestrictedMembers || m == ModeReadOnly
}

// Settings are the plugin-wide switches.
type Settings struct {
	Enabled                bool `json:"enabled"`
	RestrictMemberDMs      bool `json:"restrictMemberDMs"`
	RestrictGroupMessages  bool `json:"restrictGroupMessages"`
	RestrictChannelPosting bool `json:"restrictChannelPosting"`
	ReadOnlyChannels       bool `json:"readOnlyChannels"`
	AuditLog               bool `json:"auditLog"`
}

// DMPolicy lists the members allowed to message any other member.
type DMPolicy struct {
	PrivilegedUserIDs []string `json:"privilegedUserIds"`
}

// ChannelPolicy is the posting policy of one channel. Both lists are kept across mode changes,
// but only the list belonging to the current mode is enforced.
type ChannelPolicy struct {
	Mode              Mode     `json:"mode"`
	RestrictedUserIDs []string `json:"restrictedUserIds"`
	AllowedUserIDs    []string `json:"allowedUserIds"`
}

// Document is the complete stored policy.
type Document struct {
	SchemaVersion   int                      `json:"schemaVersion"`
	Revision        int64                    `json:"revision"`
	Settings        Settings                 `json:"settings"`
	DMPolicy        DMPolicy                 `json:"dmPolicy"`
	ChannelPolicies map[string]ChannelPolicy `json:"channelPolicies"`
}

// Default returns the policy of a new installation: member-to-member messages are blocked and
// every channel is in normal mode.
func Default() *Document {
	return &Document{
		SchemaVersion: SchemaVersion,
		Settings: Settings{
			Enabled:                true,
			RestrictMemberDMs:      true,
			RestrictGroupMessages:  true,
			RestrictChannelPosting: true,
			ReadOnlyChannels:       true,
			AuditLog:               true,
		},
		DMPolicy:        DMPolicy{PrivilegedUserIDs: []string{}},
		ChannelPolicies: map[string]ChannelPolicy{},
	}
}

// Parse decodes and validates a document.
func Parse(data []byte) (*Document, error) {
	var d Document
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("invalid policy JSON: %w", err)
	}
	if err := d.normalize(); err != nil {
		return nil, err
	}
	return &d, nil
}

// Clone returns a deep copy.
func (d *Document) Clone() *Document {
	c := *d
	c.DMPolicy.PrivilegedUserIDs = slices.Clone(d.DMPolicy.PrivilegedUserIDs)
	c.ChannelPolicies = make(map[string]ChannelPolicy, len(d.ChannelPolicies))
	for id, p := range d.ChannelPolicies {
		p.RestrictedUserIDs = slices.Clone(p.RestrictedUserIDs)
		p.AllowedUserIDs = slices.Clone(p.AllowedUserIDs)
		c.ChannelPolicies[id] = p
	}
	return &c
}

// Channel returns the policy for a channel, defaulting to normal mode.
func (d *Document) Channel(id string) ChannelPolicy {
	if p, ok := d.ChannelPolicies[id]; ok {
		return p
	}
	return ChannelPolicy{Mode: ModeNormal, RestrictedUserIDs: []string{}, AllowedUserIDs: []string{}}
}

// normalize validates the document and sorts and de-duplicates its lists.
func (d *Document) normalize() error {
	if d.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schema version %d (this plugin supports %d)", d.SchemaVersion, SchemaVersion)
	}
	var err error
	if d.DMPolicy.PrivilegedUserIDs, err = cleanIDs(d.DMPolicy.PrivilegedUserIDs); err != nil {
		return fmt.Errorf("privilegedUserIds: %w", err)
	}
	if d.ChannelPolicies == nil {
		d.ChannelPolicies = map[string]ChannelPolicy{}
	}
	for id, p := range d.ChannelPolicies {
		if !model.IsValidId(id) {
			return fmt.Errorf("invalid channel ID %q", id)
		}
		if !p.Mode.Valid() {
			return fmt.Errorf("channel %s: invalid mode %q", id, p.Mode)
		}
		if p.RestrictedUserIDs, err = cleanIDs(p.RestrictedUserIDs); err != nil {
			return fmt.Errorf("channel %s restrictedUserIds: %w", id, err)
		}
		if p.AllowedUserIDs, err = cleanIDs(p.AllowedUserIDs); err != nil {
			return fmt.Errorf("channel %s allowedUserIds: %w", id, err)
		}
		for _, u := range p.RestrictedUserIDs {
			if contains(p.AllowedUserIDs, u) {
				return fmt.Errorf("channel %s: user %s is both restricted and allowed", id, u)
			}
		}
		d.ChannelPolicies[id] = p
	}
	return nil
}

func cleanIDs(ids []string) ([]string, error) {
	if len(ids) > MaxListedIDs {
		return nil, fmt.Errorf("too many user IDs (limit %d)", MaxListedIDs)
	}
	out := append([]string{}, ids...)
	for _, id := range out {
		if !model.IsValidId(id) {
			return nil, fmt.Errorf("invalid user ID %q", id)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// The lists are always sorted, so lookups are binary searches.
func contains(ids []string, id string) bool {
	_, ok := slices.BinarySearch(ids, id)
	return ok
}

func add(ids []string, id string) []string {
	i, ok := slices.BinarySearch(ids, id)
	if ok {
		return ids
	}
	return slices.Insert(ids, i, id)
}

func remove(ids []string, id string) []string {
	i, ok := slices.BinarySearch(ids, id)
	if !ok {
		return ids
	}
	return slices.Delete(ids, i, i+1)
}

// IsPrivileged reports whether the user has "Allow Member Direct Messages".
func (d *Document) IsPrivileged(userID string) bool {
	return contains(d.DMPolicy.PrivilegedUserIDs, userID)
}

// IsRestricted reports whether the user is on the channel's restricted list.
func (p ChannelPolicy) IsRestricted(userID string) bool { return contains(p.RestrictedUserIDs, userID) }

// IsAuthorized reports whether the user is on the channel's authorized list.
func (p ChannelPolicy) IsAuthorized(userID string) bool { return contains(p.AllowedUserIDs, userID) }

func (p ChannelPolicy) memberState(userID string) string {
	switch {
	case p.IsRestricted(userID):
		return "restricted"
	case p.IsAuthorized(userID):
		return "authorized"
	default:
		return "none"
	}
}
