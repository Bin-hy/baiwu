//go:build linux

package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	goldenPublicKey  = "ebVWLo/mVPlAeLES6KmLp5AfhTrmlb7X4OORC60ElmQ="
	goldenProfile    = "eyJ2ZXJzaW9uIjoxLCJkZXZpY2VfaWQiOiJsbngtZ29sZGVuIiwibmV0d29ya19uYW1lIjoiYmluaHluZXQiLCJjcmVkZW50aWFsX3NlY3JldCI6IkFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUE9IiwicGVlcl91cmxzIjpbInRjcDovL2Vhc3l0aWVyLmV4YW1wbGUuY29tOjExMDEwIl0sImlwdjQiOiIxMC4xNC4wLjIvMTYiLCJtdHUiOjEzNjAsInJlYWR5X2FkZHIiOiIxMC4xNC4wLjE6ODAiLCJleHBpcmVzX2F0Ijo0MTAyNDQ0ODAwfQ=="
	goldenSignature  = "/Lq6zN814Q3uNr/Du5nKMtFw7hChtBHgXn2LEJTYwbc6A/SUEcgu71ZliJwZNN+wdnlELpwXBUgG3Go/ESZ2BA=="
	goldenCredential = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	goldenOrigin     = "https://baiwu.example.com:443"
)

func TestGoldenProfileVector(t *testing.T) {
	pub, err := base64.StdEncoding.DecodeString(goldenPublicKey)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(goldenProfile)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := base64.StdEncoding.DecodeString(goldenSignature)
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), raw, sig) {
		t.Fatal("golden signature does not verify")
	}
	var p profile
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	if err := validateProfile(&p); err != nil {
		t.Fatalf("golden profile invalid: %v", err)
	}
}

func goldenRequest() request {
	return request{
		Protocol:         protocolVersion,
		Cmd:              "connect",
		BackendOrigin:    "https://baiwu.example.com",
		ProfilePublicKey: goldenPublicKey,
		Profile:          goldenProfile,
		Signature:        goldenSignature,
	}
}

func TestConnectFlowAndTrust(t *testing.T) {
	m := fakeManager(t)
	resp := m.connect(goldenRequest())
	if !resp.OK || !resp.Running || resp.Ready || resp.PID <= 0 {
		t.Fatalf("unexpected connect response: %+v", resp)
	}
	t.Cleanup(func() { _ = m.stop() })

	config, err := os.ReadFile(m.config)
	if err != nil {
		t.Fatal(err)
	}
	text := string(config)
	for _, want := range []string{`network_name = "binhynet"`, `accept_dns = false`, `ipv4 = "10.14.0.2/16"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("config missing %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{goldenCredential, "ET_CREDENTIAL", "credential_secret"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("config contains %q", unwanted)
		}
	}
	info, err := os.Stat(m.config)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Fatalf("config mode = %o, want 0600", mode)
	}
	if entry, ok := m.trust.lookup(goldenOrigin); !ok || entry.ProfilePublicKey != goldenPublicKey {
		t.Fatalf("trust pin missing: %+v", entry)
	}

	newPub, newPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(goldenProfile)
	mismatch := goldenRequest()
	mismatch.ProfilePublicKey = base64.StdEncoding.EncodeToString(newPub)
	mismatch.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(newPriv, raw))
	if resp := m.connect(mismatch); resp.Code != "profile_trust_mismatch" {
		t.Fatalf("expected trust mismatch, got %+v", resp)
	}

	if resp := m.resetTrust(request{Protocol: protocolVersion, BackendOrigin: "https://baiwu.example.com"}); !resp.OK {
		t.Fatalf("reset trust failed: %+v", resp)
	}
	if resp := m.connect(mismatch); !resp.OK || !resp.Running {
		t.Fatalf("connect after reset failed: %+v", resp)
	}
}

func TestConnectRejectsBadSignature(t *testing.T) {
	m := fakeManager(t)
	req := goldenRequest()
	req.Signature = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	if resp := m.connect(req); resp.Code != "invalid_profile_signature" {
		t.Fatalf("expected signature rejection, got %+v", resp)
	}
	if _, ok := m.trust.lookup(goldenOrigin); ok {
		t.Fatal("trust should not be pinned for invalid signature")
	}
}

func TestConnectRejectsExpiredProfile(t *testing.T) {
	m := fakeManager(t)
	raw, _ := base64.StdEncoding.DecodeString(goldenProfile)
	var p profile
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	p.ExpiresAt = time.Now().Add(-time.Minute).Unix()
	updated, _ := json.Marshal(p)
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	req := goldenRequest()
	req.Profile = base64.StdEncoding.EncodeToString(updated)
	req.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, updated))
	if resp := m.connect(req); resp.Code != "invalid_profile" {
		t.Fatalf("expected expired rejection, got %+v", resp)
	}
}

func TestTrustStoreFilePermissions(t *testing.T) {
	m := fakeManager(t)
	if resp := m.connect(goldenRequest()); !resp.OK {
		t.Fatalf("connect failed: %+v", resp)
	}
	if resp := m.stop(); !resp.OK {
		t.Fatalf("stop failed: %+v", resp)
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(m.config), "trust.json"))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0600 {
		t.Fatalf("trust mode = %o, want 0600", mode)
	}
}
