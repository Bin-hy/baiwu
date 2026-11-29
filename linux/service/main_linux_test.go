//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRunHelperLifecycle(t *testing.T) {
	dir := t.TempDir()
	core := filepath.Join(dir, "fake-core.sh")
	if err := os.WriteFile(core, []byte("#!/bin/sh\ntrap 'exit 0' TERM\nwhile :; do sleep 1; done\n"), 0755); err != nil {
		t.Fatal(err)
	}
	cfg := helperConfig{
		socket:    filepath.Join(dir, "run", "helper.sock"),
		core:      core,
		config:    filepath.Join(dir, "state", "client.toml"),
		trust:     filepath.Join(dir, "state", "trust.json"),
		coreLog:   filepath.Join(dir, "logs", "core.log"),
		helperLog: filepath.Join(dir, "logs", "helper.log"),
	}
	stop := make(chan os.Signal, 1)
	done := make(chan error, 1)
	go func() { done <- runHelper(cfg, stop) }()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(cfg.socket); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, err := os.Stat(cfg.socket); err != nil {
		t.Fatalf("socket was not created: %v", err)
	}
	resp := roundTrip(t, cfg.socket, `{"protocol":2,"cmd":"status"}`)
	if !resp.OK {
		t.Fatalf("status failed: %+v", resp)
	}

	close(stop)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runHelper: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("helper did not stop")
	}
	if _, err := os.Stat(cfg.socket); !os.IsNotExist(err) {
		t.Fatalf("socket survived shutdown: %v", err)
	}
	info, err := os.Stat(cfg.helperLog)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0640 {
		t.Fatalf("helper log mode = %o, want 0640", mode)
	}
}
