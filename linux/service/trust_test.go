package main

import (
	"path/filepath"
	"testing"
)

func TestTrustStorePinMismatchReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trust.json")
	store, err := newTrustStore(path)
	if err != nil {
		t.Fatal(err)
	}
	origin := "https://baiwu.example.com:443"
	key := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	if _, ok := store.lookup(origin); ok {
		t.Fatal("unexpected initial pin")
	}
	if err := store.pin(origin, key); err != nil {
		t.Fatal(err)
	}
	if entry, ok := store.lookup(origin); !ok || entry.ProfilePublicKey != key {
		t.Fatal("pin was not stored")
	}
	reloaded, err := newTrustStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if entry, ok := reloaded.lookup(origin); !ok || entry.ProfilePublicKey != key {
		t.Fatal("pin did not persist")
	}
	if removed, err := reloaded.reset(origin); err != nil || !removed {
		t.Fatalf("reset: removed=%v err=%v", removed, err)
	}
	if _, ok := reloaded.lookup(origin); ok {
		t.Fatal("pin survived reset")
	}
}
