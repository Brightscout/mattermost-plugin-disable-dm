package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strconv"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/Brightscout/mattermost-plugin-disable-dm/server/policy"
	"github.com/Brightscout/mattermost-plugin-disable-dm/server/store"
)

const (
	userIDHeader = "Mattermost-User-Id"

	// eventPolicyChanged tells clients to refresh. It carries no details, as it goes to everyone.
	eventPolicyChanged = "policy_changed"

	maxBodyBytes   = 1 << 20
	maxImportBytes = 16 << 20
	maxBulkIDs     = 200
)

type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string { return e.message }

func badRequest(format string, args ...any) error {
	return &apiError{http.StatusBadRequest, fmt.Sprintf(format, args...)}
}

// handler returns a value to send as JSON, or an error. userID is the authenticated caller.
type handler func(r *http.Request, userID string) (any, error)

func (p *Plugin) newRouter() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/me", p.authenticated(p.getMe))
	mux.Handle("GET /api/v1/me/channels/{id}", p.authenticated(p.getMyChannel))
	mux.Handle("GET /api/v1/me/users/{id}", p.authenticated(p.getMyRecipient))

	mux.Handle("GET /api/v1/admin/policy", p.adminOnly(p.getPolicy))
	mux.Handle("PUT /api/v1/admin/settings", p.adminOnly(p.putSettings))
	mux.Handle("POST /api/v1/admin/users/dm", p.adminOnly(p.postUserDM))
	mux.Handle("POST /api/v1/admin/channels/mode", p.adminOnly(p.postChannelMode))
	mux.Handle("POST /api/v1/admin/channels/members", p.adminOnly(p.postChannelMembers))
	mux.Handle("POST /api/v1/admin/channels/reset", p.adminOnly(p.postChannelReset))
	mux.Handle("POST /api/v1/admin/channels/counts", p.adminOnly(p.postChannelCounts))
	mux.Handle("GET /api/v1/admin/audit", p.adminOnly(p.getAudit))
	mux.Handle("GET /api/v1/admin/export", p.adminOnly(p.getPolicy))
	mux.Handle("POST /api/v1/admin/import", p.adminOnly(p.postImport))
	return mux
}

// authenticated requires a logged-in user. Mattermost removes the user ID header from incoming
// requests and sets it itself after checking the session and CSRF token.
func (p *Plugin) authenticated(h handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if x := recover(); x != nil {
				p.API.LogError("Request handler panicked", "error", fmt.Sprint(x), "stack", string(debug.Stack()))
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			}
		}()
		userID := r.Header.Get(userIDHeader)
		if userID == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not logged in"})
			return
		}
		result, err := h(r, userID)
		if err == nil {
			writeJSON(w, http.StatusOK, result)
			return
		}
		var apiErr *apiError
		switch {
		case errors.As(err, &apiErr):
			writeJSON(w, apiErr.status, map[string]string{"error": apiErr.message})
		case errors.Is(err, store.ErrConflict):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		default:
			p.API.LogError("Request failed", "path", r.URL.Path, "error", err.Error())
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "The request could not be completed. See the server log for details."})
		}
	})
}

// adminOnly requires a System Admin, looked up on every request.
func (p *Plugin) adminOnly(h handler) http.Handler {
	return p.authenticated(func(r *http.Request, userID string) (any, error) {
		// Another plugin can set any user ID on requests it makes, so do not trust those.
		if r.Header.Get("Mattermost-Plugin-ID") != "" {
			return nil, &apiError{http.StatusForbidden, "not available to other plugins"}
		}
		admin, err := p.permissions.IsSystemAdmin(userID)
		if err != nil {
			return nil, err
		}
		if !admin {
			return nil, &apiError{http.StatusForbidden, "System Admin access is required"}
		}
		return h(r, userID)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decode(r *http.Request, limit int64, v any) error {
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, limit))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return badRequest("invalid request body: %v", err)
	}
	return nil
}

func (p *Plugin) getMe(_ *http.Request, userID string) (any, error) {
	return p.permissions.GetEffectiveUserPermissions(userID)
}

type accessResponse struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

func (p *Plugin) getMyChannel(r *http.Request, userID string) (any, error) {
	id := r.PathValue("id")
	// The same answer for a missing and an inaccessible channel, so private ones stay hidden.
	if !model.IsValidId(id) || !p.API.HasPermissionToChannel(userID, id, model.PermissionReadChannel) {
		return nil, &apiError{http.StatusNotFound, "channel not found"}
	}
	d := p.permissions.CanPostInChannel(userID, id)
	p.logFailure(d, userID, id)
	return accessResponse{d.Allowed(), string(d.Reason), d.Reason.Message()}, nil
}

func (p *Plugin) getMyRecipient(r *http.Request, userID string) (any, error) {
	id := r.PathValue("id")
	if !model.IsValidId(id) {
		return nil, &apiError{http.StatusNotFound, "user not found"}
	}
	d := p.permissions.CanSendDirectMessage(userID, id)
	p.logFailure(d, userID, "")
	return accessResponse{d.Allowed(), string(d.Reason), d.Reason.Message()}, nil
}

func (p *Plugin) getPolicy(*http.Request, string) (any, error) {
	return p.store.Current()
}

// commit saves a change, records it in the audit log and tells clients to refresh.
func (p *Plugin) commit(adminID string, update func(func(*policy.Document) []policy.Change) (*policy.Document, []policy.Change, error), change func(*policy.Document) []policy.Change) (any, error) {
	auditBefore := true
	doc, changes, err := update(func(d *policy.Document) []policy.Change {
		auditBefore = d.Settings.AuditLog
		return change(d)
	})
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return doc, nil
	}
	// Turning the log off is itself recorded.
	if auditBefore || doc.Settings.AuditLog {
		records := store.NewAuditRecords(adminID, changes)
		if err := p.store.AppendAudit(records); err != nil {
			// The change is already in force. Keep its record in the server log instead.
			data, _ := json.Marshal(records)
			p.API.LogError("Could not write to the audit log", "error", err.Error(), "records", string(data))
		}
	}
	p.API.PublishWebSocketEvent(eventPolicyChanged, map[string]any{}, &model.WebsocketBroadcast{})
	return doc, nil
}

func (p *Plugin) putSettings(r *http.Request, adminID string) (any, error) {
	// Pointers, so that a missing switch is an error rather than "off".
	var in struct {
		Enabled                *bool `json:"enabled"`
		RestrictMemberDMs      *bool `json:"restrictMemberDMs"`
		RestrictGroupMessages  *bool `json:"restrictGroupMessages"`
		RestrictChannelPosting *bool `json:"restrictChannelPosting"`
		ReadOnlyChannels       *bool `json:"readOnlyChannels"`
		AuditLog               *bool `json:"auditLog"`
	}
	if err := decode(r, maxBodyBytes, &in); err != nil {
		return nil, err
	}
	for _, v := range []*bool{in.Enabled, in.RestrictMemberDMs, in.RestrictGroupMessages, in.RestrictChannelPosting, in.ReadOnlyChannels, in.AuditLog} {
		if v == nil {
			return nil, badRequest("every setting is required")
		}
	}
	settings := policy.Settings{
		Enabled: *in.Enabled, RestrictMemberDMs: *in.RestrictMemberDMs, RestrictGroupMessages: *in.RestrictGroupMessages,
		RestrictChannelPosting: *in.RestrictChannelPosting, ReadOnlyChannels: *in.ReadOnlyChannels, AuditLog: *in.AuditLog,
	}
	return p.commit(adminID, p.store.Update, func(d *policy.Document) []policy.Change { return d.ApplySettings(settings) })
}

func (p *Plugin) postUserDM(r *http.Request, adminID string) (any, error) {
	var in struct {
		UserIDs []string `json:"userIds"`
		Allow   *bool    `json:"allow"`
	}
	if err := decode(r, maxBodyBytes, &in); err != nil {
		return nil, err
	}
	if in.Allow == nil {
		return nil, badRequest("allow is required")
	}
	// Removing is always possible, so that entries for deleted users can be cleaned up.
	if err := p.checkUsers(in.UserIDs, *in.Allow); err != nil {
		return nil, err
	}
	return p.commit(adminID, p.store.Update, func(d *policy.Document) []policy.Change { return d.SetPrivileged(in.UserIDs, *in.Allow) })
}

func (p *Plugin) postChannelMode(r *http.Request, adminID string) (any, error) {
	var in struct {
		ChannelIDs []string    `json:"channelIds"`
		Mode       policy.Mode `json:"mode"`
	}
	if err := decode(r, maxBodyBytes, &in); err != nil {
		return nil, err
	}
	if !in.Mode.Valid() {
		return nil, badRequest("unknown mode %q", in.Mode)
	}
	if err := p.checkChannels(in.ChannelIDs, in.Mode != policy.ModeNormal); err != nil {
		return nil, err
	}
	return p.commit(adminID, p.store.Update, func(d *policy.Document) []policy.Change { return d.SetMode(in.ChannelIDs, in.Mode) })
}

func (p *Plugin) postChannelMembers(r *http.Request, adminID string) (any, error) {
	var in struct {
		ChannelIDs []string            `json:"channelIds"`
		UserIDs    []string            `json:"userIds"`
		Action     policy.MemberAction `json:"action"`
	}
	if err := decode(r, maxBodyBytes, &in); err != nil {
		return nil, err
	}
	if !in.Action.Valid() {
		return nil, badRequest("unknown action %q", in.Action)
	}
	if err := p.checkChannels(in.ChannelIDs, in.Action.Adds()); err != nil {
		return nil, err
	}
	if err := p.checkUsers(in.UserIDs, in.Action.Adds()); err != nil {
		return nil, err
	}
	if in.Action.Adds() {
		for _, channelID := range in.ChannelIDs {
			members, appErr := p.API.GetChannelMembersByIds(channelID, in.UserIDs)
			if appErr != nil {
				return nil, appErr
			}
			isMember := map[string]bool{}
			for _, m := range members {
				isMember[m.UserId] = true
			}
			for _, userID := range in.UserIDs {
				if !isMember[userID] {
					return nil, badRequest("user %s is not a member of channel %s", userID, channelID)
				}
			}
		}
	}
	return p.commit(adminID, p.store.Update, func(d *policy.Document) []policy.Change {
		return d.SetMembers(in.ChannelIDs, in.UserIDs, in.Action)
	})
}

type channelIDs struct {
	ChannelIDs []string `json:"channelIds"`
}

func (p *Plugin) postChannelReset(r *http.Request, adminID string) (any, error) {
	var in channelIDs
	if err := decode(r, maxBodyBytes, &in); err != nil {
		return nil, err
	}
	if err := p.checkChannels(in.ChannelIDs, false); err != nil {
		return nil, err
	}
	return p.commit(adminID, p.store.Update, func(d *policy.Document) []policy.Change { return d.ResetChannels(in.ChannelIDs) })
}

func (p *Plugin) postChannelCounts(r *http.Request, _ string) (any, error) {
	var in channelIDs
	if err := decode(r, maxBodyBytes, &in); err != nil {
		return nil, err
	}
	if err := checkIDs("channel", in.ChannelIDs); err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, id := range in.ChannelIDs {
		if stats, appErr := p.API.GetChannelStats(id); appErr == nil {
			out[id] = stats.MemberCount
		}
	}
	return out, nil
}

func (p *Plugin) getAudit(r *http.Request, _ string) (any, error) {
	page, err := queryInt(r, "page", 0, 0, 1_000_000)
	if err != nil {
		return nil, err
	}
	perPage, err := queryInt(r, "per_page", 50, 1, 200)
	if err != nil {
		return nil, err
	}
	records, hasMore, err := p.store.Audit(page, perPage)
	if err != nil {
		return nil, err
	}
	return map[string]any{"records": records, "hasMore": hasMore}, nil
}

func (p *Plugin) postImport(r *http.Request, adminID string) (any, error) {
	var raw json.RawMessage
	if err := decode(r, maxImportBytes, &raw); err != nil {
		return nil, err
	}
	imported, err := policy.Parse(raw)
	if err != nil {
		return nil, badRequest("%v", err)
	}
	return p.commit(adminID, p.store.Recover, func(d *policy.Document) []policy.Change { return d.Replace(imported) })
}

func queryInt(r *http.Request, name string, def, lo, hi int) (int, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, badRequest("%s must be between %d and %d", name, lo, hi)
	}
	return n, nil
}

func checkIDs(kind string, ids []string) error {
	if len(ids) == 0 || len(ids) > maxBulkIDs {
		return badRequest("between 1 and %d %s IDs are required", maxBulkIDs, kind)
	}
	for _, id := range ids {
		if !model.IsValidId(id) {
			return badRequest("invalid %s ID %q", kind, id)
		}
	}
	return nil
}

func (p *Plugin) checkUsers(ids []string, mustExist bool) error {
	if err := checkIDs("user", ids); err != nil || !mustExist {
		return err
	}
	for _, id := range ids {
		if _, appErr := p.API.GetUser(id); appErr != nil {
			return notFoundOr(appErr, "user", id)
		}
	}
	return nil
}

func (p *Plugin) checkChannels(ids []string, mustExist bool) error {
	if err := checkIDs("channel", ids); err != nil || !mustExist {
		return err
	}
	for _, id := range ids {
		channel, appErr := p.API.GetChannel(id)
		if appErr != nil {
			return notFoundOr(appErr, "channel", id)
		}
		if channel.Type != model.ChannelTypeOpen && channel.Type != model.ChannelTypePrivate {
			return badRequest("channel %s is not a public or private channel", id)
		}
	}
	return nil
}

func notFoundOr(appErr *model.AppError, kind, id string) error {
	if appErr.StatusCode == http.StatusNotFound {
		return badRequest("%s %s does not exist", kind, id)
	}
	return appErr
}
