//go:build integration

// Package integration tests the packaged plugin on a real Mattermost server.
package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	pluginID = "com.bitit.member-permissions"
	password = "Integration-Test-1!"

	dmDenied    = "You can only send direct messages to administrators and authorized members."
	gmDenied    = "This group message includes members who are not allowed to message each other privately."
	restricted  = "You do not have permission to post messages in this channel."
	readOnly    = "You have read-only access to this channel."
	notRejected = ""
)

var (
	ctx    = context.Background()
	url    = os.Getenv("MM_TEST_URL")
	run    = strings.ToLower(model.NewId()[:8])
	admin  *actor
	admin2 *actor
	team   *model.Team
)

type actor struct {
	*model.Client4
	user *model.User
}

func TestMain(m *testing.M) {
	if url == "" {
		fmt.Println("MM_TEST_URL is not set. These tests create users and replace the plugin's configuration, so only use a throwaway server.")
		os.Exit(1)
	}
	if err := setup(); err != nil {
		fmt.Println("setup:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func setup() error {
	// The first account on an empty server becomes its System Admin.
	bootstrap := model.NewAPIv4Client(url)
	name := "integration-admin"
	_, _, _ = bootstrap.CreateUser(ctx, &model.User{Username: name, Email: name + "@example.com", Password: password})
	user, _, err := bootstrap.Login(ctx, name, password)
	if err != nil {
		return fmt.Errorf("admin login: %w", err)
	}
	if !user.IsSystemAdmin() {
		return fmt.Errorf("%s is not a System Admin; use an empty server", name)
	}
	admin = &actor{bootstrap, user}

	if err := install(); err != nil {
		return err
	}
	team, _, err = admin.CreateTeam(ctx, &model.Team{Name: "team-" + run, DisplayName: "Team " + run, Type: model.TeamOpen})
	if err != nil {
		return err
	}
	if admin2, err = newActor("admin2"); err != nil {
		return err
	}
	_, err = admin.UpdateUserRoles(ctx, admin2.user.Id, "system_user system_admin")
	return err
}

func install() error {
	file, err := os.Open(os.Getenv("PLUGIN_PACKAGE"))
	if err != nil {
		return err
	}
	defer file.Close()
	if _, _, err := admin.UploadPluginForced(ctx, file); err != nil {
		return fmt.Errorf("upload plugin: %w", err)
	}
	if _, err := admin.EnablePlugin(ctx, pluginID); err != nil {
		return fmt.Errorf("enable plugin: %w", err)
	}
	return waitReady()
}

func waitReady() error {
	for range 100 {
		if status, _ := admin.plugin("GET", "me", nil, nil); status == http.StatusOK {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("the plugin did not start")
}

func newActor(name string) (*actor, error) {
	name += "-" + strings.ToLower(model.NewId()[:10])
	user, _, err := admin.CreateUser(ctx, &model.User{Username: name, Email: name + "@example.com", Password: password})
	if err != nil {
		return nil, err
	}
	if _, _, err := admin.AddTeamMember(ctx, team.Id, user.Id); err != nil {
		return nil, err
	}
	client := model.NewAPIv4Client(url)
	if _, _, err := client.Login(ctx, name, password); err != nil {
		return nil, err
	}
	return &actor{client, user}, nil
}

func member(t *testing.T, name string) *actor {
	t.Helper()
	a, err := newActor(name)
	must(t, err)
	return a
}

func privileged(t *testing.T, name string) *actor {
	t.Helper()
	a := member(t, name)
	a.setPrivileged(t, true)
	return a
}

func (a *actor) setPrivileged(t *testing.T, allow bool) {
	t.Helper()
	adminDo(t, "POST", "users/dm", map[string]any{"userIds": []string{a.user.Id}, "allow": allow})
}

func channel(t *testing.T, kind model.ChannelType, members ...*actor) *model.Channel {
	t.Helper()
	c, _, err := admin.CreateChannel(ctx, &model.Channel{TeamId: team.Id, Name: "c-" + model.NewId(), DisplayName: "Test", Type: kind})
	must(t, err)
	for _, m := range members {
		_, _, err := admin.AddChannelMember(ctx, c.Id, m.user.Id)
		must(t, err)
	}
	return c
}

func (a *actor) dm(t *testing.T, other *actor) *model.Channel {
	t.Helper()
	c, _, err := a.CreateDirectChannel(ctx, a.user.Id, other.user.Id)
	must(t, err)
	return c
}

func setMode(t *testing.T, c *model.Channel, mode string) {
	t.Helper()
	adminDo(t, "POST", "channels/mode", map[string]any{"channelIds": []string{c.Id}, "mode": mode})
}

func setMember(t *testing.T, c *model.Channel, action string, users ...*actor) {
	t.Helper()
	ids := []string{}
	for _, u := range users {
		ids = append(ids, u.user.Id)
	}
	adminDo(t, "POST", "channels/members", map[string]any{"channelIds": []string{c.Id}, "userIds": ids, "action": action})
}

// plugin calls the plugin's API as this user.
func (a *actor) plugin(method, path string, body, out any) (int, string) {
	var data []byte
	switch b := body.(type) {
	case nil:
	case string:
		data = []byte(b)
	default:
		data, _ = json.Marshal(b)
	}
	req, _ := http.NewRequest(method, url+"/plugins/"+pluginID+"/api/v1/"+path, strings.NewReader(string(data)))
	if a.AuthToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.AuthToken)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if out != nil {
		_ = json.Unmarshal(raw, out)
	}
	return resp.StatusCode, string(raw)
}

func adminDo(t *testing.T, method, path string, body any) {
	t.Helper()
	if status, text := admin.plugin(method, "admin/"+path, body, nil); status != http.StatusOK {
		t.Fatalf("%s %s: %d %s", method, path, status, text)
	}
}

func (a *actor) post(t *testing.T, c *model.Channel, want string) *model.Post {
	t.Helper()
	return a.postAs(t, &model.Post{ChannelId: c.Id, Message: "hello"}, want)
}

func (a *actor) postAs(t *testing.T, p *model.Post, want string) *model.Post {
	t.Helper()
	created, _, err := a.CreatePost(ctx, p)
	rejected(t, "post by "+a.user.Username, err, want)
	return created
}

// rejected checks that err is this plugin's rejection for the given reason, or nil if want is "".
func rejected(t *testing.T, what string, err error, want string) {
	t.Helper()
	switch {
	case want == notRejected && err != nil:
		t.Errorf("%s: unexpectedly rejected: %v", what, err)
	case want != notRejected && err == nil:
		t.Errorf("%s: allowed, want %q", what, want)
	case want != notRejected && !strings.Contains(err.Error(), want):
		t.Errorf("%s: got error %v, want %q", what, err, want)
	}
}

func messages(t *testing.T, c *model.Channel) string {
	t.Helper()
	list, _, err := admin.GetPostsForChannel(ctx, c.Id, 0, 100, "", false, false)
	must(t, err)
	var out []string
	for _, p := range list.Posts {
		out = append(out, p.Message)
	}
	return strings.Join(out, "\n")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
