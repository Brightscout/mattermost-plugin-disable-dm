//go:build integration

package integration

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestDirectMessageMatrix(t *testing.T) {
	t.Parallel()
	r1, r2 := member(t, "reg1"), member(t, "reg2")
	p1, p2 := privileged(t, "priv1"), privileged(t, "priv2")
	for _, pair := range []struct {
		a, b *actor
		want string
	}{
		{admin, admin2, ""}, {admin, p1, ""}, {admin, r1, ""},
		{p1, p2, ""}, {p1, r1, ""}, {r1, r2, dmDenied}, {r1, r1, ""},
	} {
		c := pair.a.dm(t, pair.b)
		pair.a.post(t, c, pair.want)
		pair.b.post(t, c, pair.want)
	}
}

func TestExistingConversationAfterRevocation(t *testing.T) {
	t.Parallel()
	r, p := member(t, "reg"), privileged(t, "priv")
	c := p.dm(t, r)
	p.post(t, c, "")
	reply := r.post(t, c, "")

	p.setPrivileged(t, false)
	r.post(t, c, dmDenied)
	p.post(t, c, dmDenied)
	r.postAs(t, &model.Post{ChannelId: c.Id, RootId: reply.Id, Message: "in thread"}, dmDenied)
	text := "smuggled in an edit"
	_, _, err := r.PatchPost(ctx, reply.Id, &model.PostPatch{Message: &text})
	rejected(t, "edit", err, dmDenied)
	if strings.Contains(messagesAs(t, r, c), text) {
		t.Error("the edit was saved")
	}
}

func messagesAs(t *testing.T, a *actor, c *model.Channel) string {
	t.Helper()
	list, _, err := a.GetPostsForChannel(ctx, c.Id, 0, 100, "", false, false)
	must(t, err)
	var out []string
	for _, p := range list.Posts {
		out = append(out, p.Message)
	}
	return strings.Join(out, "\n")
}

func TestAdminRoleChangeIsImmediate(t *testing.T) {
	t.Parallel()
	a, b := member(t, "a"), member(t, "b")
	c := a.dm(t, b)
	a.post(t, c, dmDenied)
	_, err := admin.UpdateUserRoles(ctx, a.user.Id, "system_user system_admin")
	must(t, err)
	a.post(t, c, "")
	_, err = admin.UpdateUserRoles(ctx, a.user.Id, "system_user")
	must(t, err)
	a.post(t, c, dmDenied)
}

func TestGroupMessages(t *testing.T) {
	t.Parallel()
	r1, r2, p := member(t, "reg1"), member(t, "reg2"), privileged(t, "priv")
	group := func(members ...*actor) *model.Channel {
		ids := []string{}
		for _, m := range members {
			ids = append(ids, m.user.Id)
		}
		c, _, err := members[0].CreateGroupChannel(ctx, ids)
		must(t, err)
		return c
	}
	mixed := group(p, r1, r2)
	r1.post(t, mixed, gmDenied)
	p.post(t, mixed, gmDenied)
	withAdmin := group(admin, r1, r2)
	admin.post(t, withAdmin, "")
	r1.post(t, withAdmin, gmDenied)
	single := group(admin, p, r1)
	r1.post(t, single, "")
	p.post(t, single, "")
}

func TestRestrictedMember(t *testing.T) {
	t.Parallel()
	for _, kind := range []model.ChannelType{model.ChannelTypeOpen, model.ChannelTypePrivate} {
		r, other := member(t, "restricted"), member(t, "other")
		c, elsewhere := channel(t, kind, r, other), channel(t, kind, r)
		own := r.post(t, c, "")
		root := other.post(t, c, "")

		setMember(t, c, "restrict", r)
		r.post(t, c, restricted)
		r.postAs(t, &model.Post{ChannelId: c.Id, RootId: root.Id, Message: "reply"}, restricted)
		r.postAs(t, &model.Post{ChannelId: c.Id, Message: url + "/" + team.Name + "/pl/" + root.Id}, restricted) // How clients forward.
		other.post(t, c, "")
		r.post(t, elsewhere, "")
		admin.post(t, c, "")

		text := "edited"
		_, _, err := r.PatchPost(ctx, own.Id, &model.PostPatch{Message: &text})
		rejected(t, "patch", err, restricted)
		own.Message = text
		_, _, err = r.UpdatePost(ctx, own.Id, own)
		rejected(t, "update", err, restricted)
		_, err = r.PinPost(ctx, root.Id)
		rejected(t, "pin", err, restricted)

		// Reading, searching and notifications keep working.
		if !strings.Contains(messagesAs(t, r, c), "hello") {
			t.Error("cannot read the channel")
		}
		found, _, err := r.SearchPosts(ctx, team.Id, "hello", false)
		must(t, err)
		if len(found.Posts) == 0 {
			t.Error("cannot search")
		}
		other.postAs(t, &model.Post{ChannelId: c.Id, Message: "@" + r.user.Username}, "")
		m, _, err := r.GetChannelMember(ctx, c.Id, r.user.Id, "")
		must(t, err)
		if m.MentionCount == 0 {
			t.Error("mentions are not counted")
		}

		setMember(t, c, "unrestrict", r)
		r.post(t, c, "")
	}
}

func TestReadOnlyChannel(t *testing.T) {
	t.Parallel()
	for _, kind := range []model.ChannelType{model.ChannelTypeOpen, model.ChannelTypePrivate} {
		r, authorized, outsider := member(t, "reg"), member(t, "auth"), member(t, "outsider")
		c := channel(t, kind, r, authorized, admin2)
		own := r.post(t, c, "")
		setMode(t, c, "read_only")
		setMember(t, c, "authorize", authorized)

		r.post(t, c, readOnly)
		root := authorized.post(t, c, "")
		authorized.postAs(t, &model.Post{ChannelId: c.Id, RootId: root.Id, Message: "reply"}, "")
		r.postAs(t, &model.Post{ChannelId: c.Id, RootId: root.Id, Message: "reply"}, readOnly)
		admin2.post(t, c, "")
		text := "edited"
		_, _, err := r.PatchPost(ctx, own.Id, &model.PostPatch{Message: &text})
		rejected(t, "edit", err, readOnly)

		late := member(t, "late")
		_, _, err = admin.AddChannelMember(ctx, c.Id, late.user.Id)
		must(t, err)
		late.post(t, c, readOnly)

		// Being authorized grants nothing beyond native access.
		_, err = admin.RemoveUserFromChannel(ctx, c.Id, authorized.user.Id)
		must(t, err)
		for _, a := range []*actor{authorized, outsider} {
			_, resp, err := a.CreatePost(ctx, &model.Post{ChannelId: c.Id, Message: "x"})
			if err == nil || resp.StatusCode != http.StatusForbidden {
				t.Errorf("%s posted without being a member: %v", a.user.Username, err)
			}
		}
		if kind == model.ChannelTypePrivate {
			if _, _, err := authorized.GetChannel(ctx, c.Id); err == nil {
				t.Error("authorization opened a private channel")
			}
		}
	}
}

func TestVersionRestore(t *testing.T) {
	t.Parallel()
	r := member(t, "reg")
	c := channel(t, model.ChannelTypeOpen, r)
	post := r.post(t, c, "")
	text := "second version"
	_, _, err := r.PatchPost(ctx, post.Id, &model.PostPatch{Message: &text})
	must(t, err)
	history, _, err := r.GetEditHistoryForPost(ctx, post.Id)
	must(t, err)
	setMode(t, c, "read_only")
	_, _, err = r.RestorePostVersion(ctx, post.Id, history[0].Id)
	rejected(t, "restore", err, readOnly)
}

func TestUploads(t *testing.T) {
	t.Parallel()
	r, other := member(t, "reg"), member(t, "other")
	c := channel(t, model.ChannelTypeOpen, r)
	uploaded, _, err := r.UploadFile(ctx, []byte("before"), c.Id, "a.txt")
	must(t, err)
	setMember(t, c, "restrict", r)

	_, _, err = r.UploadFile(ctx, []byte("data"), c.Id, "a.txt")
	rejected(t, "upload", err, restricted)
	r.postAs(t, &model.Post{ChannelId: c.Id, FileIds: []string{uploaded.FileInfos[0].Id}}, restricted)
	dm := r.dm(t, other)
	_, _, err = r.UploadFile(ctx, []byte("data"), dm.Id, "a.txt")
	rejected(t, "upload to a DM", err, dmDenied)

	session, _, err := r.CreateUpload(ctx, &model.UploadSession{Type: model.UploadTypeAttachment, UserId: r.user.Id, ChannelId: c.Id, Filename: "b.txt", FileSize: 4})
	must(t, err)
	_, _, err = r.UploadData(ctx, session.Id, bytes.NewReader([]byte("data")))
	rejected(t, "resumable upload", err, restricted)

	open := channel(t, model.ChannelTypeOpen, r)
	_, _, err = r.UploadFile(ctx, []byte("data"), open.Id, "a.txt")
	rejected(t, "upload elsewhere", err, "")
}

func TestSlashCommands(t *testing.T) {
	t.Parallel()
	r, other := member(t, "reg"), member(t, "other")
	c := channel(t, model.ChannelTypeOpen, r)
	setMode(t, c, "read_only")
	marker := "marker-" + model.NewId()
	for _, command := range []string{"/me ", "/shrug ", "/echo "} {
		_, _, _ = r.ExecuteCommand(ctx, c.Id, command+marker)
	}
	if strings.Contains(messages(t, c), marker) {
		t.Error("a slash command posted in a read-only channel")
	}
	dm := r.dm(t, other)
	_, _, _ = r.ExecuteCommand(ctx, dm.Id, "/msg @"+other.user.Username+" "+marker)
	if strings.Contains(messagesAs(t, other, dm), marker) {
		t.Error("/msg delivered a blocked message")
	}
}

func TestWebhooks(t *testing.T) {
	t.Parallel()
	r, other := member(t, "owner"), member(t, "other")
	c := channel(t, model.ChannelTypeOpen, r)
	_, err := admin.UpdateTeamMemberRoles(ctx, team.Id, r.user.Id, "team_user team_admin") // May create webhooks.
	must(t, err)
	hook := func(owner *actor) string {
		h, _, err := owner.CreateIncomingWebhook(ctx, &model.IncomingWebhook{ChannelId: c.Id, DisplayName: "hook"})
		must(t, err)
		return h.Id
	}
	send := func(id, body string) int {
		resp, err := http.Post(url+"/hooks/"+id, "application/json", strings.NewReader(body))
		must(t, err)
		resp.Body.Close()
		return resp.StatusCode
	}
	memberHook, adminHook := hook(r), hook(admin)
	if s := send(memberHook, `{"text":"normal"}`); s != http.StatusOK {
		t.Errorf("normal channel: %d", s)
	}
	setMode(t, c, "read_only")
	if s := send(memberHook, `{"text":"blocked"}`); s != http.StatusInternalServerError { // How Mattermost reports a rejected webhook post.
		t.Errorf("member's webhook in a read-only channel: %d", s)
	}
	if s := send(memberHook, `{"text":"blocked","channel":"@`+other.user.Username+`"}`); s != http.StatusInternalServerError { // How Mattermost reports a rejected webhook post.
		t.Errorf("member's webhook to another member: %d", s)
	}
	if s := send(adminHook, `{"text":"from admin"}`); s != http.StatusOK {
		t.Errorf("admin's webhook: %d", s)
	}
	if strings.Contains(messages(t, c), "blocked") {
		t.Error("the webhook posted")
	}
}

func TestBots(t *testing.T) {
	t.Parallel()
	r1, r2 := member(t, "reg1"), member(t, "reg2")
	bot := func(owner *actor) *actor {
		b, _, err := admin.CreateBot(ctx, &model.Bot{Username: "bot-" + strings.ToLower(model.NewId()[:12])})
		must(t, err)
		if owner != admin {
			_, _, err = admin.AssignBot(ctx, b.UserId, owner.user.Id)
			must(t, err)
		}
		_, _, err = admin.AddTeamMember(ctx, team.Id, b.UserId)
		must(t, err)
		token, _, err := admin.CreateUserAccessToken(ctx, b.UserId, "test")
		must(t, err)
		client := model.NewAPIv4Client(url)
		client.SetToken(token.Token)
		return &actor{client, &model.User{Id: b.UserId, Username: b.Username}}
	}
	service, relay := bot(admin), bot(r1)
	service.post(t, service.dm(t, r2), "")
	relay.post(t, relay.dm(t, r2), dmDenied)

	c := channel(t, model.ChannelTypeOpen, service)
	service.post(t, c, "")
	setMode(t, c, "read_only")
	service.post(t, c, readOnly)
	setMember(t, c, "authorize", service)
	service.post(t, c, "")
}

func TestForgedPosts(t *testing.T) {
	t.Parallel()
	r1, r2 := member(t, "reg1"), member(t, "reg2")
	c := r1.dm(t, r2)
	r1.postAs(t, &model.Post{ChannelId: c.Id, UserId: admin.user.Id, Message: "as admin"}, dmDenied)
	r1.postAs(t, &model.Post{ChannelId: c.Id, Message: "x", Props: model.StringInterface{"from_webhook": "true", "from_bot": "true"}}, dmDenied)

	for _, kind := range []string{model.PostTypeJoinChannel, model.PostTypeBurnOnRead} {
		if _, _, err := r1.CreatePost(ctx, &model.Post{ChannelId: c.Id, Type: kind, Message: "sneaky"}); err == nil {
			t.Errorf("a post of type %s was accepted", kind)
		}
	}
	if text := messagesAs(t, r2, c); text != "" {
		t.Errorf("something was delivered: %q", text)
	}
}

func TestChannelHeader(t *testing.T) {
	t.Parallel()
	r1, r2, p := member(t, "reg1"), member(t, "reg2"), privileged(t, "priv")
	header := "secret text"
	stored := func(c *model.Channel) string {
		got, _, err := r2.GetChannel(ctx, c.Id)
		must(t, err)
		return got.Header
	}

	c := r1.dm(t, r2)
	_, _, err := r1.PatchChannel(ctx, c.Id, &model.ChannelPatch{Header: &header})
	must(t, err)
	if got := stored(c); got != "" {
		t.Errorf("header survived in a blocked DM: %q", got)
	}
	if strings.Contains(messagesAs(t, r2, c), header) {
		t.Error("the header announcement was posted")
	}

	allowed := p.dm(t, r2)
	_, _, err = p.PatchChannel(ctx, allowed.Id, &model.ChannelPatch{Header: &header})
	must(t, err)
	if got := stored(allowed); got != header {
		t.Errorf("header in an allowed DM: %q", got)
	}

	ro := channel(t, model.ChannelTypeOpen, r1, r2)
	setMode(t, ro, "read_only")
	_, _, _ = r1.PatchChannel(ctx, ro.Id, &model.ChannelPatch{Header: &header, Purpose: &header, DisplayName: &header})
	got, _, err := r2.GetChannel(ctx, ro.Id)
	must(t, err)
	if got.Header != "" || got.Purpose != "" || got.DisplayName != "Test" {
		t.Errorf("read-only channel details changed: %+v", got)
	}
}

// Documents a known gap: this endpoint calls no plugin hook. If this test fails, Mattermost has
// changed and the documentation should be updated.
func TestKnownGapChannelPut(t *testing.T) {
	t.Parallel()
	r1, r2 := member(t, "reg1"), member(t, "reg2")
	c := r1.dm(t, r2)
	c.Header = "not blocked"
	_, _, err := r1.UpdateChannel(ctx, c)
	must(t, err)
	got, _, err := r2.GetChannel(ctx, c.Id)
	must(t, err)
	if got.Header != "not blocked" {
		t.Error("the gap is closed")
	}
}
