package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeBackendOrigin(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{"https://binerp.example.com", "https://binerp.example.com:443", true},
		{"https://binerp.example.com/path", "https://binerp.example.com:443", true},
		{"http://127.0.0.1:18082", "http://127.0.0.1:18082", true},
		{"http://localhost:18082", "http://localhost:18082", true},
		{"http://binerp.example.com", "", false},
		{"ftp://binerp.example.com", "", false},
		{"", "", false},
	}
	for _, test := range tests {
		got, err := normalizeBackendOrigin(test.input)
		if test.ok && (err != nil || got != test.want) {
			t.Errorf("normalize(%q) = %q, %v; want %q", test.input, got, err, test.want)
		}
		if !test.ok && err == nil {
			t.Errorf("normalize(%q) should fail", test.input)
		}
	}
}

func TestTrustStorePinResetAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trust.json")
	store, err := newTrustStore(path)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if _, _, err := decodeProfilePublicKey(key); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.lookup("https://binerp.example.com:443"); ok {
		t.Fatal("unexpected initial pin")
	}
	if err := store.pin("https://binerp.example.com:443", key); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("trust file mode = %o", info.Mode().Perm())
	}
	reloaded, err := newTrustStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if entry, ok := reloaded.lookup("https://binerp.example.com:443"); !ok || entry.ProfilePublicKey != key {
		t.Fatalf("pin not persisted: %+v %v", entry, ok)
	}
	removed, err := reloaded.reset("https://binerp.example.com:443")
	if err != nil || !removed {
		t.Fatalf("reset = %v, %v", removed, err)
	}
	if _, ok := reloaded.lookup("https://binerp.example.com:443"); ok {
		t.Fatal("pin not removed")
	}
}

func TestDecodeProfilePublicKey(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if _, canonical, err := decodeProfilePublicKey(key); err != nil || canonical != key {
		t.Fatalf("decode = %q, %v", canonical, err)
	}
	if _, _, err := decodeProfilePublicKey("not-base64"); err == nil {
		t.Fatal("invalid key accepted")
	}
	if _, _, err := decodeProfilePublicKey(base64.StdEncoding.EncodeToString([]byte("short"))); err == nil {
		t.Fatal("short key accepted")
	}
}
