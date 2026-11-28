package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type trustEntry struct {
	ProfilePublicKey string `json:"profile_public_key"`
	PinnedAt         int64  `json:"pinned_at"`
}

type trustStore struct {
	path    string
	mu      sync.Mutex
	entries map[string]trustEntry
}

func newTrustStore(path string) (*trustStore, error) {
	store := &trustStore{path: path, entries: map[string]trustEntry{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return store, nil
	}
	if err := json.Unmarshal(raw, &store.entries); err != nil {
		return nil, fmt.Errorf("parse trust store: %w", err)
	}
	if store.entries == nil {
		store.entries = map[string]trustEntry{}
	}
	return store, nil
}

func (s *trustStore) lookup(origin string) (trustEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[origin]
	return entry, ok
}

func (s *trustStore) pin(origin, publicKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.entries[origin]; ok && existing.ProfilePublicKey == publicKey {
		return nil
	}
	if s.entries == nil {
		s.entries = map[string]trustEntry{}
	}
	s.entries[origin] = trustEntry{ProfilePublicKey: publicKey, PinnedAt: time.Now().Unix()}
	return s.saveLocked()
}

func (s *trustStore) reset(origin string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[origin]; !ok {
		return false, nil
	}
	delete(s.entries, origin)
	return true, s.saveLocked()
}

func (s *trustStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(s.path, 0600)
}
