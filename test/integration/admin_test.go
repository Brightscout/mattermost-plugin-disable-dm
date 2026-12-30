//go:build integration

package integration

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
)

type policyDoc struct {
	Revision int64
	DMPolicy struct{ PrivilegedUserIDs []string }
	Channels map[string]struct {
		Mode                              string
		RestrictedUserIDs, AllowedUserIDs []string
	} `json:"channelPolicies"`
}

func TestAdminAPIAccess(t *testing.T) {
	t.Parallel()
	r, p := member(t, "reg"), privileged(t, "priv")
	anonymous := &actor{model.NewAPIv4Client(url), nil}
	self := map[string]any{"userIds": []string{r.user.Id}, "allow": true}
	for _, call := range []struct {
		method, path string
		body         any
	}{
		{"GET", "admin/policy", nil}, {"GET", "admin/export", nil}, {"GET", "admin/audit", nil},
		{"POST", "admin/users/dm", self}, {"PUT", "admin/settings", map[string]any{"enabled": false}},
		{"POST", "admin/channels/mode", nil}, {"POST", "admin/channels/members", nil},
		{"POST", "admin/channels/reset", nil}, {"POST", "admin/import", nil},
	} {
		if s, _ := anonymous.plugin(call.method, call.path, call.body, nil); s != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d", call.path, s)
		}
		for _, a := range []*actor{r, p} {
			if s, _ := a.plugin(call.method, call.path, call.body, nil); s != http.StatusForbidden {
				t.Errorf("%s %s: %d", a.user.Username, call.path, s)
			}
		}
	}

	// A forged identity header is dropped by the server.
	req, _ := http.NewRequest("GET", url+"/plugins/"+pluginID+"/api/v1/admin/policy", nil)
	req.Header.Set("Mattermost-User-Id", admin.user.Id)
	resp, err := http.DefaultClient.Do(req)
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("forged identity: %d", resp.StatusCode)
	}

	// Cookie sessions need a CSRF token to change anything.
	req, _ = http.NewRequest("POST", url+"/plugins/"+pluginID+"/api/v1/admin/channels/reset", strings.NewReader(`{}`))
	req.AddCookie(&http.Cookie{Name: "MMAUTHTOKEN", Value: admin.AuthToken})
	resp, err = http.DefaultClient.Do(req)
	must(t, err)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("request without CSRF token: %d", resp.StatusCode)
	}
}

func TestMemberAPI(t *testing.T) {
	t.Parallel()
	r1, r2, outsider := member(t, "reg1"), member(t, "reg2"), member(t, "outsider")
	c := channel(t, model.ChannelTypePrivate, r1)
	setMode(t, c, "read_only")
	var access struct{ Message string }
	r1.plugin("GET", "me/channels/"+c.Id, nil, &access)
	if access.Message != readOnly {
		t.Errorf("channel: %+v", access)
	}
	r1.plugin("GET", "me/users/"+r2.user.Id, nil, &access)
	if access.Message != dmDenied {
		t.Errorf("recipient: %+v", access)
	}
	if s, _ := outsider.plugin("GET", "me/channels/"+c.Id, nil, nil); s != http.StatusNotFound {
		t.Errorf("private channel visible to an outsider: %d", s)
	}
}

func TestConcurrentAdministrators(t *testing.T) {
	t.Parallel()
	users := []*actor{member(t, "u1"), member(t, "u2"), member(t, "u3")}
	c := channel(t, model.ChannelTypeOpen, users...)
	var wg sync.WaitGroup
	for i, u := range users {
		caller := []*actor{admin, admin2}[i%2]
		wg.Go(func() {
			if s, text := caller.plugin("POST", "admin/users/dm", map[string]any{"userIds": []string{u.user.Id}, "allow": true}, nil); s != 200 {
				t.Error(s, text)
			}
		})
		wg.Go(func() {
			if s, text := caller.plugin("POST", "admin/channels/members", map[string]any{"channelIds": []string{c.Id}, "userIds": []string{u.user.Id}, "action": "restrict"}, nil); s != 200 {
				t.Error(s, text)
			}
		})
	}
	wg.Wait()
	var doc policyDoc
	admin.plugin("GET", "admin/policy", nil, &doc)
	if n := len(doc.Channels[c.Id].RestrictedUserIDs); n != 3 {
		t.Errorf("%d restrictions, want 3", n)
	}
	for _, u := range users {
		if !strings.Contains(strings.Join(doc.DMPolicy.PrivilegedUserIDs, " "), u.user.Id) {
			t.Errorf("permission of %s lost", u.user.Username)
		}
	}
}

func TestInvalidTargets(t *testing.T) {
	t.Parallel()
	dm := admin.dm(t, member(t, "reg"))
	for path, body := range map[string]string{
		"admin/users/dm":        `{"userIds":["` + model.NewId() + `"],"allow":true}`,
		"admin/channels/mode":   `{"channelIds":["` + model.NewId() + `"],"mode":"read_only"}`,
		"admin/channels/reset":  `{"channelIds":["../../x"]}`,
		"admin/import":          `{"schemaVersion":99}`,
		"admin/channels/mode?1": `{"channelIds":["` + dm.Id + `"],"mode":"read_only"}`,
	} {
		if s, text := admin.plugin("POST", path, body, nil); s != http.StatusBadRequest {
			t.Errorf("%s: %d %s", path, s, text)
		}
	}
}

// This test restarts and replaces the plugin, so it does not run alongside the others.
func TestConfigurationSurvivesRestartAndUpgrade(t *testing.T) {
	r := member(t, "reg")
	c := channel(t, model.ChannelTypeOpen, r)
	setMode(t, c, "read_only")
	_, before := admin.plugin("GET", "admin/export", nil, nil)
	check := func(stage string) {
		if _, after := admin.plugin("GET", "admin/export", nil, nil); after != before {
			t.Errorf("%s changed the configuration", stage)
		}
		r.post(t, c, readOnly)
	}

	_, err := admin.DisablePlugin(ctx, pluginID)
	must(t, err)
	r.post(t, c, "") // Mattermost does not consult a disabled plugin.
	_, err = admin.EnablePlugin(ctx, pluginID)
	must(t, err)
	must(t, waitReady())
	check("restart")

	must(t, install())
	check("upgrade")

	_, err = admin.RemovePlugin(ctx, pluginID)
	must(t, err)
	must(t, install())
	check("reinstall")

	if s, text := admin.plugin("POST", "admin/import", before, nil); s != http.StatusOK {
		t.Errorf("import: %d %s", s, text)
	}
	r.post(t, c, readOnly)
	var log struct {
		Records []struct{ Action, AdminUserID string }
	}
	admin.plugin("GET", "admin/audit?per_page=1", nil, &log)
	if len(log.Records) != 1 || log.Records[0].Action != "policy.import" || log.Records[0].AdminUserID != admin.user.Id {
		t.Errorf("audit: %+v", log)
	}
}
