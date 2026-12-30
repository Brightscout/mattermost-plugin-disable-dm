package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

// fakeAPI is an in-memory Mattermost. Calling a method it does not implement panics.
type fakeAPI struct {
	plugin.API

	mu        sync.Mutex
	users     map[string]*model.User
	bots      map[string]*model.Bot
	channels  map[string]*model.Channel
	members   map[string][]string
	posts     map[string]*model.Post
	sessions  map[string]string
	editors   map[string]bool // Users with edit_others_posts.
	kv        map[string][]byte
	ephemeral []*model.Post
	events    []string
	errors    []string

	failKV, failUsers, failChannels, failMembers bool
	panicUsers                                   bool
	beforeCAS                                    func()
}

func appErr(status int) *model.AppError { return model.NewAppError("fake", "fake", nil, "", status) }

func (f *fakeAPI) GetUser(id string) (*model.User, *model.AppError) {
	if f.panicUsers {
		panic("boom")
	}
	if f.failUsers {
		return nil, appErr(500)
	}
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, appErr(http.StatusNotFound)
}

func (f *fakeAPI) GetBot(id string, _ bool) (*model.Bot, *model.AppError) {
	if b, ok := f.bots[id]; ok {
		return b, nil
	}
	return nil, appErr(http.StatusNotFound)
}

func (f *fakeAPI) GetPost(id string) (*model.Post, *model.AppError) {
	if p, ok := f.posts[id]; ok {
		return p, nil
	}
	return nil, appErr(http.StatusNotFound)
}

func (f *fakeAPI) GetChannel(id string) (*model.Channel, *model.AppError) {
	if f.failChannels {
		return nil, appErr(500)
	}
	if c, ok := f.channels[id]; ok {
		cp := *c
		return &cp, nil
	}
	return nil, appErr(http.StatusNotFound)
}

func (f *fakeAPI) UpdateChannel(c *model.Channel) (*model.Channel, *model.AppError) {
	f.channels[c.Id] = c
	return c, nil
}

func (f *fakeAPI) GetChannelMembers(id string, _, _ int) (model.ChannelMembers, *model.AppError) {
	if f.failMembers {
		return nil, appErr(500)
	}
	var out model.ChannelMembers
	for _, u := range f.members[id] {
		out = append(out, model.ChannelMember{ChannelId: id, UserId: u})
	}
	return out, nil
}

func (f *fakeAPI) GetChannelMembersByIds(id string, userIDs []string) (model.ChannelMembers, *model.AppError) {
	var out model.ChannelMembers
	for _, u := range userIDs {
		if f.isMember(id, u) {
			out = append(out, model.ChannelMember{ChannelId: id, UserId: u})
		}
	}
	return out, nil
}

func (f *fakeAPI) isMember(channelID, userID string) bool {
	for _, u := range f.members[channelID] {
		if u == userID {
			return true
		}
	}
	return false
}

func (f *fakeAPI) GetChannelStats(id string) (*model.ChannelStats, *model.AppError) {
	return &model.ChannelStats{ChannelId: id, MemberCount: int64(len(f.members[id]))}, nil
}

func (f *fakeAPI) HasPermissionToChannel(userID, channelID string, perm *model.Permission) bool {
	if perm.Id == model.PermissionEditOthersPosts.Id {
		return f.editors[userID] || f.users[userID].IsSystemAdmin()
	}
	return f.isMember(channelID, userID)
}

func (f *fakeAPI) GetSession(id string) (*model.Session, *model.AppError) {
	if u, ok := f.sessions[id]; ok {
		return &model.Session{Id: id, UserId: u}, nil
	}
	return nil, appErr(http.StatusNotFound)
}

func (f *fakeAPI) SendEphemeralPost(_ string, p *model.Post) *model.Post {
	f.ephemeral = append(f.ephemeral, p)
	return p
}

func (f *fakeAPI) PublishWebSocketEvent(event string, payload map[string]any, _ *model.WebsocketBroadcast) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, fmt.Sprint(event, len(payload)))
}

func (f *fakeAPI) LogError(msg string, _ ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.errors = append(f.errors, msg)
}

func (f *fakeAPI) KVGet(key string) ([]byte, *model.AppError) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failKV {
		return nil, appErr(500)
	}
	return bytes.Clone(f.kv[key]), nil
}

func (f *fakeAPI) KVCompareAndSet(key string, old, updated []byte) (bool, *model.AppError) {
	if hook := f.beforeCAS; hook != nil {
		f.beforeCAS = nil
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failKV {
		return false, appErr(500)
	}
	if !bytes.Equal(f.kv[key], old) {
		return false, nil
	}
	f.kv[key] = bytes.Clone(updated)
	return true, nil
}

func (f *fakeAPI) KVDelete(key string) *model.AppError {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.kv, key)
	return nil
}

// id makes a readable, valid 26-character Mattermost ID.
func id(name string) string { return name + strings.Repeat("0", 26-len(name)) }

type env struct {
	*testing.T
	api *fakeAPI
	p   *Plugin
}

// newEnv has two admins, two privileged members and three regular members, plus bots.
func newEnv(t *testing.T) *env {
	api := &fakeAPI{
		users: map[string]*model.User{}, bots: map[string]*model.Bot{}, channels: map[string]*model.Channel{},
		members: map[string][]string{}, posts: map[string]*model.Post{}, sessions: map[string]string{},
		editors: map[string]bool{}, kv: map[string][]byte{},
	}
	e := &env{T: t, api: api}
	for _, n := range []string{"admin1", "admin2"} {
		api.users[id(n)] = &model.User{Id: id(n), Roles: "system_user system_admin"}
	}
	for _, n := range []string{"priv1", "priv2", "reg1", "reg2", "reg3"} {
		api.users[id(n)] = &model.User{Id: id(n), Roles: "system_user"}
	}
	api.users[id("exadmin")] = &model.User{Id: id("exadmin"), Roles: "system_user system_admin", DeleteAt: 1}
	for bot, owner := range map[string]string{"botplugin": "playbooks", "botadmin": id("admin1"), "botreg": id("reg1"), "botgone": id("deleted")} {
		api.users[id(bot)] = &model.User{Id: id(bot), Roles: "system_user", IsBot: true}
		api.bots[id(bot)] = &model.Bot{UserId: id(bot), OwnerId: owner}
	}
	for u := range api.users {
		api.sessions["s-"+u] = u
	}
	e.channel("town", model.ChannelTypeOpen, "admin1", "priv1", "reg1", "reg2", "botplugin", "botadmin")
	e.channel("other", model.ChannelTypePrivate, "admin1", "reg1", "reg2")
	e.start()
	e.ok(e.admin("POST", "users/dm", map[string]any{"userIds": []string{id("priv1"), id("priv2")}, "allow": true}))
	return e
}

// start activates a fresh plugin process on the same server data.
func (e *env) start() {
	e.p = &Plugin{}
	e.p.SetAPI(e.api)
	if err := e.p.OnActivate(); err != nil {
		e.Fatal(err)
	}
}

func (e *env) channel(name string, kind model.ChannelType, members ...string) string {
	c := &model.Channel{Id: id(name), Type: kind, Name: name}
	for _, m := range members {
		e.api.members[c.Id] = append(e.api.members[c.Id], id(m))
	}
	if kind == model.ChannelTypeDirect {
		c.Name = model.GetDMNameFromIds(id(members[0]), id(members[len(members)-1]))
	}
	e.api.channels[c.Id] = c
	return c.Id
}

// post returns the rejection reason, or "" if the post is allowed.
func (e *env) post(user, channelID string) string {
	_, reason := e.p.MessageWillBePosted(&plugin.Context{}, &model.Post{UserId: id(user), ChannelId: channelID, Message: "hi"})
	return reason
}

func (e *env) edit(editor, author, channelID string, change func(*model.Post)) string {
	old := &model.Post{Id: id("post"), UserId: id(author), ChannelId: channelID, Message: "old"}
	updated := old.Clone()
	change(updated)
	out, reason := e.p.MessageWillBeUpdated(&plugin.Context{SessionId: "s-" + id(editor)}, updated, old)
	if (out == nil) != (reason != "") {
		e.Fatalf("inconsistent result: %v %q", out, reason)
	}
	return reason
}

func (e *env) want(what, got, want string) {
	e.Helper()
	if got != want {
		e.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func (e *env) request(user, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
	if user != "" {
		r.Header.Set("Mattermost-User-Id", id(user))
	}
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	e.p.ServeHTTP(nil, w, r)
	return w
}
