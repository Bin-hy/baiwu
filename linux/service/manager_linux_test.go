//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fakeManager(t *testing.T) *manager {
	t.Helper()
	dir := t.TempDir()
	core := filepath.Join(dir, "fake-core.sh")
	script := "#!/bin/sh\ntrap 'exit 0' TERM\nwhile :; do sleep 1; done\n"
	if err := os.WriteFile(core, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	m, err := newManager(core, filepath.Join(dir, "client.toml"), dir, filepath.Join(dir, "logs", "core.log"), filepath.Join(dir, "trust.json"))
	if err != nil {
		t.Fatal(err)
	}
	m.tunPath = ""
	m.connectWait = 300 * time.Millisecond
	m.readyIP = "203.0.113.99"
	return m
}

func TestManagerStartStopFakeCore(t *testing.T) {
	m := fakeManager(t)
	resp := m.startCore()
	if !resp.OK || !resp.Running || resp.Ready {
		t.Fatalf("unexpected start response: %+v", resp)
	}
	if !m.running() {
		t.Fatal("manager should be running")
	}
	stopped := m.stop()
	if !stopped.OK || stopped.Running {
		t.Fatalf("unexpected stop response: %+v", stopped)
	}
	if m.running() {
		t.Fatal("manager should be stopped")
	}
}

func TestCheckTUN(t *testing.T) {
	m := fakeManager(t)
	m.tunPath = filepath.Join(t.TempDir(), "missing")
	if err := m.checkTUN(); err == nil {
		t.Fatal("expected missing tun error")
	}
	present := filepath.Join(t.TempDir(), "tun")
	if err := os.WriteFile(present, nil, 0600); err != nil {
		t.Fatal(err)
	}
	m.tunPath = present
	if err := m.checkTUN(); err != nil {
		t.Fatalf("unexpected tun error: %v", err)
	}
}
