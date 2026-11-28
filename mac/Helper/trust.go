package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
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

func normalizeBackendOrigin(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("backend origin is required")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("invalid backend origin")
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", fmt.Errorf("invalid backend origin")
	}
	port := parsed.Port()
	if port == "" {
		if scheme == "http" {
			port = "80"
		} else {
			port = "443"
		}
	}
	switch scheme {
	case "https":
	case "http":
		if !isLoopbackHost(host) {
			return "", fmt.Errorf("http backend is only allowed on loopback")
		}
	default:
		return "", fmt.Errorf("backend origin must use https or loopback http")
	}
	return scheme + "://" + net.JoinHostPort(host, port), nil
}

func isLoopbackHost(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func decodeProfilePublicKey(raw string) (ed25519.PublicKey, string, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(decoded) != ed25519.PublicKeySize {
		return nil, "", fmt.Errorf("invalid profile public key")
	}
	key := ed25519.PublicKey(decoded)
	return key, base64.StdEncoding.EncodeToString(decoded), nil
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
	if err := os.Chmod(tmp, 0600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(s.path, 0600)
}
