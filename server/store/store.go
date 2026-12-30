// Package store persists the policy and audit log in the plugin KV store.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"

	"github.com/Brightscout/mattermost-plugin-disable-dm/server/policy"
)

const (
	policyKey   = "policy"
	maxAttempts = 10
)

// ErrConflict is returned when a change kept colliding with other writers.
var ErrConflict = errors.New("the policy is being changed by someone else, try again")

// KV is the part of the plugin API used for storage.
type KV interface {
	KVGet(key string) ([]byte, *model.AppError)
	KVCompareAndSet(key string, oldValue, newValue []byte) (bool, *model.AppError)
	KVDelete(key string) *model.AppError
}

// Store holds the policy in memory and writes it through to the KV store.
type Store struct {
	kv KV

	mu     sync.RWMutex
	cached *policy.Document

	// writeMu serializes writers in this process. Compare-and-set protects against others.
	writeMu sync.Mutex
	auditMu sync.Mutex
}

// New returns a store. Nothing is read until it is first used.
func New(kv KV) *Store { return &Store{kv: kv} }

// Current returns the policy. Callers must not modify it. After a storage failure it keeps trying
// to load, and returns an error until that succeeds.
func (s *Store) Current() (*policy.Document, error) {
	s.mu.RLock()
	d := s.cached
	s.mu.RUnlock()
	if d != nil {
		return d, nil
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.RLock()
	d = s.cached
	s.mu.RUnlock()
	if d != nil {
		return d, nil
	}
	d, _, err := s.load()
	if err != nil {
		return nil, err
	}
	s.setCache(d)
	return d, nil
}

func (s *Store) setCache(d *policy.Document) {
	s.mu.Lock()
	s.cached = d
	s.mu.Unlock()
}

func (s *Store) load() (*policy.Document, []byte, error) {
	raw, appErr := s.kv.KVGet(policyKey)
	if appErr != nil {
		return nil, nil, fmt.Errorf("read policy: %w", appErr)
	}
	if raw == nil {
		return policy.Default(), nil, nil
	}
	d, err := policy.Parse(raw)
	if err != nil {
		return nil, raw, fmt.Errorf("stored policy is unusable: %w", err)
	}
	return d, raw, nil
}

// Update applies change to the latest policy and saves it. If another writer got there first, the
// change is applied again to the new version, so neither is lost. change may run several times.
func (s *Store) Update(change func(*policy.Document) []policy.Change) (*policy.Document, []policy.Change, error) {
	return s.update(change, false)
}

// Recover works like Update but starts from the defaults if the stored policy cannot be parsed.
// It is used for imports, so that an administrator can repair a damaged policy.
func (s *Store) Recover(change func(*policy.Document) []policy.Change) (*policy.Document, []policy.Change, error) {
	return s.update(change, true)
}

func (s *Store) update(change func(*policy.Document) []policy.Change, recoverCorrupt bool) (*policy.Document, []policy.Change, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	for attempt := range maxAttempts {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * 5 * time.Millisecond)
		}
		current, raw, err := s.load()
		if err != nil {
			s.setCache(nil)
			if !recoverCorrupt || raw == nil {
				return nil, nil, err
			}
			current = policy.Default()
		}

		next := current.Clone()
		changes := change(next)
		if len(changes) == 0 {
			s.setCache(current)
			return current, nil, nil
		}
		next.Revision++
		data, err := json.Marshal(next)
		if err != nil {
			return nil, nil, fmt.Errorf("encode policy: %w", err)
		}

		saved, appErr := s.kv.KVCompareAndSet(policyKey, raw, data)
		if appErr != nil {
			// The write may or may not have happened, so the cache can no longer be trusted.
			s.setCache(nil)
			return nil, nil, fmt.Errorf("save policy: %w", appErr)
		}
		if saved {
			s.setCache(next)
			return next, changes, nil
		}
	}
	s.setCache(nil)
	return nil, nil, ErrConflict
}
