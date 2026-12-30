package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/Brightscout/mattermost-plugin-disable-dm/server/policy"
	"github.com/Brightscout/mattermost-plugin-disable-dm/server/store"
)

func (e *env) admin(method, path string, body any) *httptest.ResponseRecorder {
	data, err := json.Marshal(body)
	if err != nil {
		e.Fatal(err)
	}
	return e.request("admin1", method, "admin/"+path, string(data))
}

func (e *env) ok(w *httptest.ResponseRecorder) {
	e.Helper()
	if w.Code != http.StatusOK {
		e.Fatalf("status %d: %s", w.Code, w.Body)
	}
}

func (e *env) status(what string, w *httptest.ResponseRecorder, want int) {
	e.Helper()
	if w.Code != want {
		e.Errorf("%s: status %d, want %d: %s", what, w.Code, want, w.Body)
	}
}

func (e *env) members(action, channelID, user string) {
	e.Helper()
	e.ok(e.admin("POST", "channels/members", map[string]any{"channelIds": []string{channelID}, "userIds": []string{id(user)}, "action": action}))
}

func (e *env) mode(mode string, channels ...string) {
	e.Helper()
	e.ok(e.admin("POST", "channels/mode", map[string]any{"channelIds": channels, "mode": mode}))
}

func (e *env) policy() *policy.Document {
	e.Helper()
	d, err := e.p.store.Current()
	if err != nil {
		e.Fatal(err)
	}
	return d
}

func (e *env) audit(query string) (out struct {
	Records []store.AuditRecord
	HasMore bool
}) {
	e.Helper()
	w := e.request("admin1", "GET", "admin/audit"+query, "")
	e.ok(w)
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		e.Fatal(err)
	}
	return out
}

func TestAdminAuthorization(t *testing.T) {
	e := newEnv(t)
	before := e.policy().Revision
	for _, r := range []struct{ method, path, body string }{
		{"GET", "admin/policy", ""},
		{"GET", "admin/export", ""},
		{"GET", "admin/audit", ""},
		{"PUT", "admin/settings", `{"enabled":false}`},
		{"POST", "admin/users/dm", `{"userIds":["` + id("reg1") + `"],"allow":true}`},
		{"POST", "admin/channels/mode", `{"channelIds":["` + id("town") + `"],"mode":"read_only"}`},
		{"POST", "admin/channels/members", `{}`},
		{"POST", "admin/channels/reset", `{}`},
		{"POST", "admin/channels/counts", `{}`},
		{"POST", "admin/import", `{}`},
	} {
		e.status("anonymous "+r.path, e.request("", r.method, r.path, r.body), http.StatusUnauthorized)
		for _, u := range []string{"reg1", "priv1", "exadmin"} {
			e.status(u+" "+r.path, e.request(u, r.method, r.path, r.body), http.StatusForbidden)
		}
		e.status("via another plugin "+r.path, e.request("admin1", r.method, r.path, r.body, "Mattermost-Plugin-ID", "x"), http.StatusForbidden)
	}
	if e.policy().Revision != before {
		t.Error("policy changed")
	}
	// Role claims made by the client are ignored.
	e.status("forged role", e.request("reg1", "GET", "admin/policy", "", "X-Roles", "system_admin"), http.StatusForbidden)
	e.api.failUsers = true
	e.status("role unavailable", e.request("admin1", "GET", "admin/policy", ""), http.StatusInternalServerError)
}

func TestAdminValidation(t *testing.T) {
	e := newEnv(t)
	dm := e.channel("dm", model.ChannelTypeDirect, "reg1", "reg2")
	town := `"` + id("town") + `"`
	many := strings.TrimSuffix(strings.Repeat(`"`+id("reg1")+`",`, 201), ",")
	for _, r := range []struct{ method, path, body string }{
		{"PUT", "settings", `{"enabled":true}`},
		{"PUT", "settings", `not json`},
		{"POST", "users/dm", `{"userIds":["` + id("reg1") + `"]}`},
		{"POST", "users/dm", `{"userIds":["bad"],"allow":true}`},
		{"POST", "users/dm", `{"userIds":["` + id("nobody") + `"],"allow":true}`},
		{"POST", "users/dm", `{"userIds":[],"allow":true}`},
		{"POST", "users/dm", `{"userIds":[` + many + `],"allow":true}`},
		{"POST", "users/dm", `{"userIds":["` + id("reg1") + `"],"allow":true,"extra":1}`},
		{"POST", "channels/mode", `{"channelIds":[` + town + `],"mode":"silent"}`},
		{"POST", "channels/mode", `{"channelIds":["` + id("nowhere") + `"],"mode":"read_only"}`},
		{"POST", "channels/mode", `{"channelIds":["` + dm + `"],"mode":"read_only"}`},
		{"POST", "channels/members", `{"channelIds":[` + town + `],"userIds":["` + id("reg1") + `"],"action":"ban"}`},
		{"POST", "channels/members", `{"channelIds":[` + town + `],"userIds":["` + id("reg3") + `"],"action":"authorize"}`},
		{"POST", "import", `{"schemaVersion":2}`},
		{"POST", "import", `{"schemaVersion":1,"dmPolicy":{"privilegedUserIds":["x"]}}`},
		{"POST", "import", `{"schemaVersion":1,"channelPolicies":{` + town + `:{"mode":"read_only","restrictedUserIds":["` + id("a") + `"],"allowedUserIds":["` + id("a") + `"]}}}`},
		{"GET", "audit?per_page=1000", ``},
		{"GET", "audit?page=-1", ``},
	} {
		e.status(r.path+" "+r.body, e.request("admin1", r.method, "admin/"+r.path, r.body), http.StatusBadRequest)
	}
	if got := e.policy().Revision; got != 1 {
		t.Errorf("revision %d: an invalid request changed the policy", got)
	}
	// Entries for deleted users and channels can still be removed.
	e.ok(e.admin("POST", "users/dm", map[string]any{"userIds": []string{id("nobody")}, "allow": false}))
	e.ok(e.admin("POST", "channels/reset", map[string]any{"channelIds": []string{id("nowhere")}}))
}

func TestBulkChanges(t *testing.T) {
	e := newEnv(t)
	town, other := id("town"), id("other")
	e.ok(e.admin("POST", "channels/members", map[string]any{
		"channelIds": []string{town, other}, "userIds": []string{id("reg1"), id("reg2")}, "action": "restrict",
	}))
	for _, c := range []string{town, other} {
		p := e.policy().Channel(c)
		if p.Mode != policy.ModeRestrictedMembers || len(p.RestrictedUserIDs) != 2 {
			t.Errorf("channel %s: %+v", c, p)
		}
	}
	// One invalid ID rejects the whole request.
	e.status("partly invalid", e.admin("POST", "users/dm", map[string]any{"userIds": []string{id("reg1"), id("nobody")}, "allow": true}), http.StatusBadRequest)
	if e.policy().IsPrivileged(id("reg1")) {
		t.Error("partly applied")
	}
	e.ok(e.admin("POST", "channels/reset", map[string]any{"channelIds": []string{town, other}}))
	if n := len(e.policy().ChannelPolicies); n != 0 {
		t.Errorf("%d policies left", n)
	}
}

func TestModeTransitionsKeepLists(t *testing.T) {
	e := newEnv(t)
	town := id("town")
	e.members("restrict", town, "reg1")
	e.members("authorize", town, "reg2")
	e.mode("read_only", town)
	e.want("authorized", e.post("reg2", town), "")
	e.mode("normal", town)
	e.want("normal", e.post("reg1", town), "")
	e.mode("restricted_members", town)
	e.want("restriction is back", e.post("reg1", town), restricted)
	e.members("authorize", town, "reg1")
	if p := e.policy().Channel(town); p.IsRestricted(id("reg1")) || !p.IsAuthorized(id("reg1")) {
		t.Errorf("on both lists: %+v", p)
	}
}

func TestPersistence(t *testing.T) {
	e := newEnv(t)
	e.mode("read_only", id("town"))
	e.start()
	e.want("after restart", e.post("reg1", id("town")), readOnly)
	if !e.policy().IsPrivileged(id("priv1")) {
		t.Error("permission lost")
	}
}

func TestConcurrentChanges(t *testing.T) {
	e := newEnv(t)
	var wg sync.WaitGroup
	for _, u := range []string{"reg1", "reg2", "reg3"} {
		wg.Go(func() {
			e.status(u, e.admin("POST", "users/dm", map[string]any{"userIds": []string{id(u)}, "allow": true}), http.StatusOK)
		})
	}
	for _, c := range []string{"town", "other"} {
		wg.Go(func() {
			e.status(c, e.admin("POST", "channels/mode", map[string]any{"channelIds": []string{id(c)}, "mode": "read_only"}), http.StatusOK)
		})
	}
	wg.Wait()
	d := e.policy()
	if len(d.DMPolicy.PrivilegedUserIDs) != 5 || len(d.ChannelPolicies) != 2 || d.Revision != 6 {
		t.Errorf("lost an update: %+v", d)
	}
	if n := len(e.audit("").Records); n != 7 {
		t.Errorf("%d audit records, want 7", n)
	}

	// Another process saves between this one's read and write. Both changes must survive.
	second := store.New(e.api)
	e.api.beforeCAS = func() {
		if _, _, err := second.Update(func(d *policy.Document) []policy.Change { return d.SetPrivileged([]string{id("reg1")}, false) }); err != nil {
			t.Error(err)
		}
	}
	e.mode("normal", id("town"))
	d = e.policy()
	if d.IsPrivileged(id("reg1")) || d.Channel(id("town")).Mode != policy.ModeNormal {
		t.Errorf("conflicting update lost: %+v", d)
	}
}

func TestStorageFailureOnWrite(t *testing.T) {
	e := newEnv(t)
	e.api.failKV = true
	e.status("write", e.admin("POST", "channels/mode", map[string]any{"channelIds": []string{id("town")}, "mode": "read_only"}), http.StatusInternalServerError)
	e.want("blocked while storage is down", e.post("reg1", id("town")), unavailable)
	e.api.failKV = false
	e.want("restored", e.post("reg1", id("town")), "")
}

func TestExportImport(t *testing.T) {
	e := newEnv(t)
	e.members("restrict", id("town"), "reg1")
	exported := e.request("admin1", "GET", "admin/export", "").Body.String()
	e.ok(e.admin("POST", "channels/reset", map[string]any{"channelIds": []string{id("town")}}))
	revision := e.policy().Revision
	e.ok(e.request("admin1", "POST", "admin/import", exported))
	e.want("restored", e.post("reg1", id("town")), restricted)
	if e.policy().Revision != revision+1 {
		t.Error("the revision must not go backwards")
	}

	// A damaged policy blocks members, and an import repairs it.
	e.api.kv["policy"] = []byte("{damaged")
	e.start()
	e.want("damaged", e.post("reg2", id("other")), unavailable)
	e.status("edit damaged", e.admin("POST", "channels/mode", map[string]any{"channelIds": []string{id("town")}, "mode": "normal"}), http.StatusInternalServerError)
	e.ok(e.request("admin1", "POST", "admin/import", exported))
	e.want("repaired", e.post("reg2", id("other")), "")
}

func TestAuditLog(t *testing.T) {
	e := newEnv(t)
	e.members("restrict", id("town"), "reg1")
	e.members("restrict", id("town"), "reg1") // No change, so no record.
	got := e.audit("").Records
	if len(got) != 4 { // Two grants, one mode switch, one restriction.
		t.Fatalf("%d records: %+v", len(got), got)
	}
	r := got[1]
	if r.AdminUserID != id("admin1") || r.TargetUserID != id("reg1") || r.TargetChannelID != id("town") ||
		r.Previous != "none" || r.Updated != "restricted" || r.Action != policy.ActionChannelMember || r.Timestamp == 0 {
		t.Errorf("record: %+v", r)
	}

	off := policy.Default().Settings
	off.AuditLog = false
	e.ok(e.admin("PUT", "settings", off))
	e.want("switching off is recorded", e.audit("").Records[0].Updated, "auditLog=false")
	e.mode("read_only", id("other"))
	if n := len(e.audit("").Records); n != 5 {
		t.Errorf("%d records after switching off, want 5", n)
	}
}

func TestAuditPagingAndRetention(t *testing.T) {
	s := store.New(newEnv(t).api)
	const total = 10_450
	for i := 0; i < total; i += 95 {
		n := min(95, total-i)
		records := make([]store.AuditRecord, n)
		for j := range records {
			records[j].Timestamp = int64(i + j + 1)
		}
		if err := s.AppendAudit(records); err != nil {
			t.Fatal(err)
		}
	}
	next, seen := int64(total), 0
	for page := 0; ; page++ {
		records, more, err := s.Audit(page, 150)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range records {
			if r.AdminUserID == "" && r.Timestamp != next {
				t.Fatalf("got %d, want %d", r.Timestamp, next)
			}
			next--
			seen++
		}
		if !more {
			break
		}
	}
	if seen < 9_800 || seen > 10_000 {
		t.Errorf("kept %d records", seen)
	}
}

func TestMemberEndpoints(t *testing.T) {
	e := newEnv(t)
	e.mode("read_only", id("other"))
	get := func(user, path string) (out accessResponse) {
		w := e.request(user, "GET", path, "")
		e.ok(w)
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	e.want("read-only", get("reg1", "me/channels/"+id("other")).Message, readOnly)
	e.want("open", get("reg1", "me/channels/"+id("town")).Message, "")
	e.want("dm", get("reg1", "me/users/"+id("reg2")).Message, dmDenied)
	e.want("dm to admin", get("reg1", "me/users/"+id("admin1")).Message, "")

	// A private channel looks the same as a missing one to people outside it.
	hidden := e.request("priv1", "GET", "me/channels/"+id("other"), "")
	missing := e.request("priv1", "GET", "me/channels/"+id("nowhere"), "")
	e.status("private", hidden, http.StatusNotFound)
	e.want("same answer", hidden.Body.String(), missing.Body.String())

	w := e.request("reg1", "GET", "me", "")
	e.ok(w)
	if strings.Contains(w.Body.String(), id("priv1")) {
		t.Error("leaks other users")
	}
}
