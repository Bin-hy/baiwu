package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func validProfile() profile {
	return profile{
		Version:          1,
		DeviceID:         "mac-0123456789abcdef",
		NetworkName:      "labnet",
		CredentialSecret: base64.StdEncoding.EncodeToString(make([]byte, 32)),
		PeerURLs:         []string{"tcp://relay.example.com:11010"},
		IPv4:             "10.10.0.10/24",
		MTU:              1360,
		ReadyAddr:        "10.10.0.1:80",
		ExpiresAt:        time.Now().Add(time.Hour).Unix(),
	}
}

func TestValidateProfile(t *testing.T) {
	p := validProfile()
	if err := validateProfile(&p); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}

	missing := validProfile()
	missing.CredentialSecret = ""
	if err := validateProfile(&missing); err == nil {
		t.Fatal("expected missing credential to be rejected")
	}

	expired := validProfile()
	expired.ExpiresAt = time.Now().Add(-time.Minute).Unix()
	if err := validateProfile(&expired); err == nil {
		t.Fatal("expected expired profile to be rejected")
	}

	badPeer := validProfile()
	badPeer.PeerURLs = []string{"ftp://relay.example.com:21"}
	if err := validateProfile(&badPeer); err == nil {
		t.Fatal("expected unsupported peer scheme to be rejected")
	}

	badIPv4 := validProfile()
	badIPv4.IPv4 = "2001:db8::1/64"
	if err := validateProfile(&badIPv4); err == nil {
		t.Fatal("expected ipv6 to be rejected")
	}
}

func TestWriteProfileConfigOmitsCredential(t *testing.T) {
	dir := t.TempDir()
	m := &manager{
		config:  filepath.Join(dir, "client.toml"),
		workDir: dir,
	}
	p := validProfile()
	if err := m.writeProfileConfig(p); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(m.config)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("config mode = %o", info.Mode().Perm())
	}
	raw, err := os.ReadFile(m.config)
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if strings.Contains(content, p.CredentialSecret) {
		t.Fatal("credential secret must not be written into config")
	}
	if strings.Contains(content, "network_secret") {
		t.Fatal("network secret must not be used")
	}
	if !strings.Contains(content, `network_name = "labnet"`) {
		t.Fatalf("unexpected config: %s", content)
	}
}

func TestStatusNotReadyBeforeStart(t *testing.T) {
	m := &manager{}
	resp := m.status()
	if !resp.OK || resp.Running || resp.Ready {
		t.Fatalf("unexpected idle status: %+v", resp)
	}
}
