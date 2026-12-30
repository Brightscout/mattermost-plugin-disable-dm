package policy

import (
	"encoding/json"
	"strconv"
)

// Audit action names.
const (
	ActionSettingChanged = "setting.changed"
	ActionDMPermission   = "user.dm_permission"
	ActionChannelMode    = "channel.mode"
	ActionChannelMember  = "channel.member"
	ActionChannelReset   = "channel.reset"
	ActionImport         = "policy.import"
)

// Change describes one effective modification, for the audit log.
type Change struct {
	Action    string
	UserID    string
	ChannelID string
	Previous  string
	Updated   string
}

// MemberAction is a change to a member's posting rights in a channel.
type MemberAction string

const (
	MemberRestrict    MemberAction = "restrict"
	MemberUnrestrict  MemberAction = "unrestrict"
	MemberAuthorize   MemberAction = "authorize"
	MemberUnauthorize MemberAction = "unauthorize"
)

// Valid reports whether a is a known action.
func (a MemberAction) Valid() bool {
	return a == MemberRestrict || a == MemberUnrestrict || a == MemberAuthorize || a == MemberUnauthorize
}

// Adds reports whether the action puts members on a list.
func (a MemberAction) Adds() bool { return a == MemberRestrict || a == MemberAuthorize }

// The functions below modify d in place and return only the changes that had an effect.

// ApplySettings replaces the plugin-wide switches.
func (d *Document) ApplySettings(s Settings) []Change {
	var out []Change
	diff := func(name string, before, after bool) {
		if before != after {
			out = append(out, Change{
				Action:   ActionSettingChanged,
				Previous: name + "=" + strconv.FormatBool(before),
				Updated:  name + "=" + strconv.FormatBool(after),
			})
		}
	}
	diff("enabled", d.Settings.Enabled, s.Enabled)
	diff("restrictMemberDMs", d.Settings.RestrictMemberDMs, s.RestrictMemberDMs)
	diff("restrictGroupMessages", d.Settings.RestrictGroupMessages, s.RestrictGroupMessages)
	diff("restrictChannelPosting", d.Settings.RestrictChannelPosting, s.RestrictChannelPosting)
	diff("readOnlyChannels", d.Settings.ReadOnlyChannels, s.ReadOnlyChannels)
	diff("auditLog", d.Settings.AuditLog, s.AuditLog)
	d.Settings = s
	return out
}

// SetPrivileged grants or revokes "Allow Member Direct Messages".
func (d *Document) SetPrivileged(userIDs []string, allow bool) []Change {
	var out []Change
	for _, id := range userIDs {
		if d.IsPrivileged(id) == allow {
			continue
		}
		c := Change{Action: ActionDMPermission, UserID: id, Previous: "denied", Updated: "allowed"}
		if allow {
			d.DMPolicy.PrivilegedUserIDs = add(d.DMPolicy.PrivilegedUserIDs, id)
		} else {
			d.DMPolicy.PrivilegedUserIDs = remove(d.DMPolicy.PrivilegedUserIDs, id)
			c.Previous, c.Updated = c.Updated, c.Previous
		}
		out = append(out, c)
	}
	return out
}

// SetMode changes the posting mode of channels and keeps their lists.
func (d *Document) SetMode(channelIDs []string, mode Mode) []Change {
	var out []Change
	for _, id := range channelIDs {
		p := d.Channel(id)
		if p.Mode == mode {
			continue
		}
		out = append(out, Change{Action: ActionChannelMode, ChannelID: id, Previous: string(p.Mode), Updated: string(mode)})
		p.Mode = mode
		d.putChannel(id, p)
	}
	return out
}

// SetMembers applies a member action to every user in every channel. A user is never on both
// lists. Restricting someone in a normal-mode channel switches it to restricted members mode, as
// the restriction would otherwise silently have no effect.
func (d *Document) SetMembers(channelIDs, userIDs []string, action MemberAction) []Change {
	var out []Change
	for _, channelID := range channelIDs {
		p := d.Channel(channelID)
		for _, userID := range userIDs {
			before := p.memberState(userID)
			switch action {
			case MemberRestrict:
				p.AllowedUserIDs = remove(p.AllowedUserIDs, userID)
				p.RestrictedUserIDs = add(p.RestrictedUserIDs, userID)
			case MemberAuthorize:
				p.RestrictedUserIDs = remove(p.RestrictedUserIDs, userID)
				p.AllowedUserIDs = add(p.AllowedUserIDs, userID)
			case MemberUnrestrict:
				p.RestrictedUserIDs = remove(p.RestrictedUserIDs, userID)
			case MemberUnauthorize:
				p.AllowedUserIDs = remove(p.AllowedUserIDs, userID)
			}
			if after := p.memberState(userID); after != before {
				out = append(out, Change{Action: ActionChannelMember, UserID: userID, ChannelID: channelID, Previous: before, Updated: after})
			}
		}
		if action == MemberRestrict && p.Mode == ModeNormal && len(userIDs) > 0 {
			out = append(out, Change{Action: ActionChannelMode, ChannelID: channelID, Previous: string(ModeNormal), Updated: string(ModeRestrictedMembers)})
			p.Mode = ModeRestrictedMembers
		}
		d.putChannel(channelID, p)
	}
	return out
}

// ResetChannels returns channels to normal mode and clears both lists.
func (d *Document) ResetChannels(channelIDs []string) []Change {
	var out []Change
	for _, id := range channelIDs {
		p, ok := d.ChannelPolicies[id]
		if !ok {
			continue
		}
		previous, _ := json.Marshal(p)
		out = append(out, Change{Action: ActionChannelReset, ChannelID: id, Previous: string(previous), Updated: string(ModeNormal)})
		delete(d.ChannelPolicies, id)
	}
	return out
}

// Replace overwrites the policy with an imported one.
func (d *Document) Replace(imported *Document) []Change {
	summary := func(x *Document) string {
		return strconv.Itoa(len(x.DMPolicy.PrivilegedUserIDs)) + " privileged users, " +
			strconv.Itoa(len(x.ChannelPolicies)) + " channel policies"
	}
	c := Change{Action: ActionImport, Previous: summary(d), Updated: summary(imported)}
	revision := d.Revision
	*d = *imported.Clone()
	d.Revision = revision
	return []Change{c}
}

func (d *Document) putChannel(id string, p ChannelPolicy) {
	if p.Mode == ModeNormal && len(p.RestrictedUserIDs) == 0 && len(p.AllowedUserIDs) == 0 {
		delete(d.ChannelPolicies, id)
		return
	}
	d.ChannelPolicies[id] = p
}
