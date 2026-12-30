package store

import (
	"encoding/json"
	"fmt"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/Brightscout/mattermost-plugin-disable-dm/server/policy"
)

const (
	auditHeadKey     = "audit_head"
	auditSegmentSize = 200
	auditMaxSegments = 50
)

// AuditRecord is one administrative permission change.
type AuditRecord struct {
	ID              string `json:"id"`
	Timestamp       int64  `json:"timestamp"`
	AdminUserID     string `json:"adminUserId"`
	Action          string `json:"action"`
	TargetUserID    string `json:"targetUserId,omitempty"`
	TargetChannelID string `json:"targetChannelId,omitempty"`
	Previous        string `json:"previous"`
	Updated         string `json:"updated"`
}

// NewAuditRecords converts policy changes into records.
func NewAuditRecords(adminID string, changes []policy.Change) []AuditRecord {
	now := model.GetMillis()
	out := make([]AuditRecord, 0, len(changes))
	for _, c := range changes {
		out = append(out, AuditRecord{
			ID: model.NewId(), Timestamp: now, AdminUserID: adminID, Action: c.Action,
			TargetUserID: c.UserID, TargetChannelID: c.ChannelID, Previous: c.Previous, Updated: c.Updated,
		})
	}
	return out
}

func segmentKey(n int) string { return fmt.Sprintf("audit_seg_%08d", n) }

func (s *Store) readJSON(key string, v any) ([]byte, error) {
	raw, appErr := s.kv.KVGet(key)
	if appErr != nil {
		return nil, fmt.Errorf("read %s: %w", key, appErr)
	}
	if raw == nil {
		return nil, nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return nil, fmt.Errorf("decode %s: %w", key, err)
	}
	return raw, nil
}

func (s *Store) writeJSON(key string, old []byte, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	saved, appErr := s.kv.KVCompareAndSet(key, old, data)
	if appErr != nil {
		return fmt.Errorf("write %s: %w", key, appErr)
	}
	if !saved {
		return fmt.Errorf("write %s: %w", key, ErrConflict)
	}
	return nil
}

// AppendAudit adds records to the log and drops the oldest segment once the log is full.
func (s *Store) AppendAudit(records []AuditRecord) error {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()

	var head int
	rawHead, err := s.readJSON(auditHeadKey, &head)
	if err != nil {
		return err
	}
	for len(records) > 0 {
		var segment []AuditRecord
		rawSegment, err := s.readJSON(segmentKey(head), &segment)
		if err != nil {
			return err
		}
		if room := auditSegmentSize - len(segment); room > 0 {
			n := min(room, len(records))
			if err := s.writeJSON(segmentKey(head), rawSegment, append(segment, records[:n]...)); err != nil {
				return err
			}
			records = records[n:]
			continue
		}
		if err := s.writeJSON(auditHeadKey, rawHead, head+1); err != nil {
			return err
		}
		head++
		rawHead, _ = json.Marshal(head)
		if old := head - auditMaxSegments; old >= 0 {
			if appErr := s.kv.KVDelete(segmentKey(old)); appErr != nil {
				return fmt.Errorf("drop old audit records: %w", appErr)
			}
		}
	}
	return nil
}

// Audit returns one page of records, newest first, and whether older ones exist.
func (s *Store) Audit(page, perPage int) ([]AuditRecord, bool, error) {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()

	var head int
	if _, err := s.readJSON(auditHeadKey, &head); err != nil {
		return nil, false, err
	}
	skip := page * perPage
	out := []AuditRecord{}
	for n := head; n >= 0 && n > head-auditMaxSegments; n-- {
		var segment []AuditRecord
		if _, err := s.readJSON(segmentKey(n), &segment); err != nil {
			return nil, false, err
		}
		if skip >= len(segment) {
			skip -= len(segment)
			continue
		}
		for i := len(segment) - 1 - skip; i >= 0; i-- {
			if len(out) == perPage {
				return out, true, nil
			}
			out = append(out, segment[i])
		}
		skip = 0
	}
	return out, false, nil
}
