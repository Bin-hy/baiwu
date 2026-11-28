package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

func signedProfile(t *testing.T) (profile, []byte, ed25519.PublicKey) {
	t.Helper()
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := profile{
		Version: 1, DeviceID: "win-test-device", NetworkName: "binhynet",
		CredentialSecret: base64.StdEncoding.EncodeToString(make([]byte, 32)),
		PeerURLs:         []string{"tcp://easytier.example.com:11010"},
		IPv4:             "10.14.0.2/16", MTU: 1360, ReadyAddr: "10.14.0.1:80",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return p, raw, publicKey
}

func TestProfileValidation(t *testing.T) {
	p, _, _ := signedProfile(t)
	if err := validateProfile(&p); err != nil {
		t.Fatal(err)
	}
}

func TestProfileRejectsExpiredAndBadPeer(t *testing.T) {
	p, _, _ := signedProfile(t)
	p.ExpiresAt = time.Now().Add(-time.Minute).Unix()
	if err := validateProfile(&p); err == nil {
		t.Fatal("expected expired profile rejection")
	}
	p, _, _ = signedProfile(t)
	p.PeerURLs = []string{"ftp://example.com:21"}
	if err := validateProfile(&p); err == nil {
		t.Fatal("expected unsupported peer rejection")
	}
}

func TestBackendOriginNormalization(t *testing.T) {
	cases := map[string]string{
		"https://baiwu.example.com/": "https://baiwu.example.com:443",
		"http://127.0.0.1:8080":      "http://127.0.0.1:8080",
		"https://baiwu.example.com":  "https://baiwu.example.com:443",
	}
	for input, want := range cases {
		got, err := normalizeBackendOrigin(input)
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		if got != want {
			t.Fatalf("%s: got %s want %s", input, got, want)
		}
	}
	if _, err := normalizeBackendOrigin("http://10.0.0.1:8080"); err == nil {
		t.Fatal("expected non-loopback http rejection")
	}
}
