package main

import (
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"

	"github.com/Brightscout/mattermost-plugin-disable-dm/server/permissions"
	"github.com/Brightscout/mattermost-plugin-disable-dm/server/policy"
)

var (
	dmDenied    = permissions.ReasonDirect.Message()
	gmDenied    = permissions.ReasonGroup.Message()
	readOnly    = permissions.ReasonReadOnly.Message()
	restricted  = permissions.ReasonRestricted.Message()
	unavailable = permissions.ReasonUnavailable.Message()
)

func TestDirectMessages(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct{ from, to, want string }{
		{"reg1", "reg2", dmDenied},
		{"reg1", "admin1", ""},
		{"admin1", "reg1", ""},
		{"admin1", "admin2", ""},
		{"admin1", "priv1", ""},
		{"priv1", "admin1", ""},
		{"priv1", "reg1", ""},
		{"reg1", "priv1", ""},
		{"priv1", "priv2", ""},
		{"reg1", "reg1", ""},
		{"reg1", "botplugin", ""},
		{"botplugin", "reg1", ""},
		{"botadmin", "reg1", ""},
		{"botreg", "reg2", dmDenied}, // A member's own bot is no way around the rule.
		{"reg2", "botreg", dmDenied},
		{"botgone", "reg1", dmDenied},
		{"exadmin", "reg1", dmDenied},
		{"reg1", "unknown", unavailable},
	} {
		dm := e.channel("dm", model.ChannelTypeDirect, tc.from, tc.to)
		e.want(tc.from+" to "+tc.to, e.post(tc.from, dm), tc.want)
	}
}

func TestDirectMessagePermissionIsImmediate(t *testing.T) {
	e := newEnv(t)
	dm := e.channel("dm", model.ChannelTypeDirect, "priv1", "reg1")
	e.want("before", e.post("reg1", dm), "")
	e.ok(e.admin("POST", "users/dm", map[string]any{"userIds": []string{id("priv1")}, "allow": false}))
	e.want("revoked, reply", e.post("reg1", dm), dmDenied)
	e.want("revoked, sender", e.post("priv1", dm), dmDenied)

	e.api.users[id("reg1")].Roles = "system_user system_admin"
	e.want("promoted", e.post("reg1", dm), "")
	e.api.users[id("reg1")].Roles = "system_user"
	e.want("demoted", e.post("reg1", dm), dmDenied)
}

func TestGroupMessages(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		from    string
		members []string
		want    string
	}{
		{"reg1", []string{"reg1", "reg2", "reg3"}, gmDenied},
		{"reg1", []string{"reg1", "reg2", "admin1"}, gmDenied},
		{"priv1", []string{"priv1", "reg1", "reg2"}, gmDenied},
		{"admin1", []string{"admin1", "reg1", "reg2"}, ""},
		{"reg1", []string{"reg1", "priv1", "admin1"}, ""},
		{"reg1", []string{"reg1", "priv1", "botplugin"}, ""},
	} {
		gm := e.channel("gm", model.ChannelTypeGroup)
		e.api.members[gm] = nil
		e.channel("gm", model.ChannelTypeGroup, tc.members...)
		e.want(tc.from+" in group", e.post(tc.from, gm), tc.want)
	}
	e.api.failMembers = true
	e.want("members unavailable", e.post("reg1", id("gm")), unavailable)
}

func TestChannelRestrictions(t *testing.T) {
	e := newEnv(t)
	town, other := id("town"), id("other")
	e.want("normal", e.post("reg1", town), "")
	e.members("restrict", town, "reg1")
	e.want("restricted", e.post("reg1", town), restricted)
	e.want("unrestricted member", e.post("reg2", town), "")
	e.want("other channel", e.post("reg1", other), "")
	e.want("edit own", e.edit("reg1", "reg1", town, func(p *model.Post) { p.Message = "new" }), restricted)
	e.want("edit elsewhere", e.edit("reg1", "reg1", other, func(p *model.Post) { p.Message = "new" }), "")

	_, reply := e.p.MessageWillBePosted(nil, &model.Post{UserId: id("reg1"), ChannelId: town, RootId: id("root")})
	e.want("thread reply", reply, restricted)

	// Admins stay exempt even when listed.
	e.members("restrict", town, "admin1")
	e.want("listed admin", e.post("admin1", town), "")
	e.members("unrestrict", town, "reg1")
	e.want("lifted", e.post("reg1", town), "")
}

func TestReadOnlyChannels(t *testing.T) {
	e := newEnv(t)
	town := id("town")
	e.mode("read_only", town)
	e.want("member", e.post("reg1", town), readOnly)
	e.want("privileged for DMs only", e.post("priv1", town), readOnly)
	e.want("bot", e.post("botplugin", town), readOnly)
	e.want("admin", e.post("admin1", town), "")
	e.want("newly joined", e.post("reg3", town), readOnly)
	e.members("authorize", town, "reg1")
	e.want("authorized", e.post("reg1", town), "")
	e.want("authorized edit", e.edit("reg1", "reg1", town, func(p *model.Post) { p.Message = "x" }), "")

	_, join := e.p.MessageWillBePosted(nil, &model.Post{UserId: id("reg3"), ChannelId: town, Type: model.PostTypeJoinChannel})
	e.want("join message", join, "")
	e.members("unauthorize", town, "reg1")
	e.want("revoked", e.post("reg1", town), readOnly)
}

func TestEditsByOthers(t *testing.T) {
	e := newEnv(t)
	town := id("town")
	e.mode("read_only", town)
	e.members("authorize", town, "botplugin")
	message := func(p *model.Post) { p.Message = "new" }
	pin := func(p *model.Post) { p.IsPinned = true }

	e.want("button on an integration's post", e.edit("reg1", "botplugin", town, message), "")
	e.want("pin", e.edit("reg1", "botplugin", town, pin), readOnly)
	e.api.editors[id("reg1")] = true
	e.want("moderator who may edit others' posts", e.edit("reg1", "botplugin", town, message), readOnly)
	e.want("admin", e.edit("admin1", "reg1", town, message), "")
	e.want("unauthorized author", e.edit("reg2", "reg1", town, message), readOnly)

	old := &model.Post{UserId: id("botplugin"), ChannelId: town}
	out, reason := e.p.MessageWillBeUpdated(&plugin.Context{SessionId: "expired"}, old.Clone(), old)
	if out != nil || reason != unavailable {
		t.Errorf("unknown editor: got %v %q", out, reason)
	}
	if out, reason = e.p.MessageWillBeUpdated(&plugin.Context{}, old.Clone(), old); out == nil {
		t.Errorf("plugin updating its own post: %q", reason)
	}
}

func TestUploads(t *testing.T) {
	e := newEnv(t)
	upload := func(user, channel string) string {
		_, reason := e.p.FileWillBeUploaded(nil, &model.FileInfo{
			Path: "20260101/teams/noteam/channels/" + id(channel) + "/users/" + id(user) + "/" + id("file") + "/a.txt",
		}, nil, nil)
		return reason
	}
	e.want("normal", upload("reg1", "town"), "")
	e.members("restrict", id("town"), "reg1")
	e.want("restricted", upload("reg1", "town"), restricted)
	e.want("elsewhere", upload("reg1", "other"), "")
	e.channel("dm", model.ChannelTypeDirect, "reg1", "reg2")
	e.want("dm", upload("reg1", "dm"), dmDenied)
	_, server := e.p.FileWillBeUploaded(nil, &model.FileInfo{Path: "bookmark/x"}, nil, nil)
	e.want("server upload", server, "")
}

func TestChannelTextIsReverted(t *testing.T) {
	e := newEnv(t)
	dm := e.channel("dm", model.ChannelTypeDirect, "reg1", "reg2")
	change := func(user, before, after string) string {
		e.api.channels[dm].Header = after
		_, reason := e.p.MessageWillBePosted(nil, &model.Post{
			UserId: id(user), ChannelId: dm, Type: model.PostTypeHeaderChange,
			Props: model.StringInterface{"old_header": before, "new_header": after},
		})
		return reason
	}
	e.want("denied", change("reg1", "before", "secret"), dmDenied)
	e.want("header", e.api.channels[dm].Header, "before")
	dm = e.channel("dm2", model.ChannelTypeDirect, "reg1", "priv1")
	e.want("allowed", change("reg1", "", "topic"), "")
	e.want("header kept", e.api.channels[dm].Header, "topic")
}

func TestSettingsSwitches(t *testing.T) {
	e := newEnv(t)
	dm := e.channel("dm", model.ChannelTypeDirect, "reg1", "reg2")
	gm := e.channel("gm", model.ChannelTypeGroup, "reg1", "reg2", "reg3")
	e.members("restrict", id("town"), "reg1")
	e.mode("read_only", id("other"))
	check := func(name, wantDM, wantGM, wantRestricted, wantReadOnly string) {
		t.Helper()
		e.want(name+" dm", e.post("reg1", dm), wantDM)
		e.want(name+" gm", e.post("reg1", gm), wantGM)
		e.want(name+" restricted", e.post("reg1", id("town")), wantRestricted)
		e.want(name+" read-only", e.post("reg1", id("other")), wantReadOnly)
	}
	set := func(change func(*policy.Settings)) {
		s := policy.Default().Settings
		change(&s)
		e.ok(e.admin("PUT", "settings", s))
	}
	check("all on", dmDenied, gmDenied, restricted, readOnly)
	set(func(s *policy.Settings) { s.RestrictMemberDMs = false })
	check("dm off", "", gmDenied, restricted, readOnly)
	set(func(s *policy.Settings) { s.RestrictGroupMessages = false })
	check("gm off", dmDenied, "", restricted, readOnly)
	set(func(s *policy.Settings) { s.RestrictChannelPosting = false })
	check("posting off", dmDenied, gmDenied, "", readOnly)
	set(func(s *policy.Settings) { s.ReadOnlyChannels = false })
	check("read-only off", dmDenied, gmDenied, restricted, "")
	set(func(s *policy.Settings) { s.Enabled = false })
	check("disabled", "", "", "", "")
}

func TestFailsClosed(t *testing.T) {
	e := newEnv(t)
	e.mode("read_only", id("town"))
	dm := e.channel("dm", model.ChannelTypeDirect, "reg1", "priv1")

	e.api.failUsers = true
	e.want("user lookup, dm", e.post("reg1", dm), unavailable)
	e.want("user lookup, channel", e.post("admin1", id("town")), unavailable)
	e.api.failUsers = false

	e.api.failChannels = true
	e.want("channel lookup", e.post("reg1", dm), unavailable)
	e.api.failChannels = false

	e.api.panicUsers = true
	e.want("panic", e.post("reg1", dm), unavailable)
	e.api.panicUsers = false

	e.api.failKV = true
	e.start()
	e.want("policy unreadable, member", e.post("reg1", id("other")), unavailable)
	e.want("policy unreadable, admin", e.post("admin1", id("other")), "")
	e.api.failKV = false
	e.want("recovers without a restart", e.post("reg1", id("other")), "")
	if len(e.api.errors) == 0 {
		t.Error("failures were not logged")
	}
}

func TestRejectionNotice(t *testing.T) {
	e := newEnv(t)
	dm := e.channel("dm", model.ChannelTypeDirect, "reg1", "reg2")
	e.post("reg1", dm)
	if len(e.api.ephemeral) != 1 || e.api.ephemeral[0].Message != dmDenied {
		t.Errorf("notice: %v", e.api.ephemeral)
	}
	webhook := &model.Post{UserId: id("reg1"), ChannelId: dm}
	webhook.AddProp(model.PostPropsFromWebhook, "true")
	_, reason := e.p.MessageWillBePosted(nil, webhook)
	e.want("webhook of a regular member", reason, dmDenied)
	if len(e.api.ephemeral) != 1 {
		t.Error("webhooks should not produce notices")
	}
}

func TestCanUpdatePost(t *testing.T) {
	e := newEnv(t)
	e.api.posts[id("p")] = &model.Post{Id: id("p"), UserId: id("reg1"), ChannelId: id("town")}
	e.members("restrict", id("town"), "reg1")
	e.want("restricted", string(e.p.permissions.CanUpdatePost(id("reg1"), id("p")).Reason), "restricted_member")
	e.want("other", string(e.p.permissions.CanUpdatePost(id("reg2"), id("p")).Reason), "")
	e.want("missing", string(e.p.permissions.CanUpdatePost(id("reg2"), id("q")).Reason), "unavailable")
}
