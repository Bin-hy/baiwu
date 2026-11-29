//go:build linux

package main

import (
	"bufio"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func testSocket(t *testing.T, authorize func(uint32) bool) (*manager, *socketServer, string) {
	t.Helper()
	m := fakeManager(t)
	path := filepath.Join(t.TempDir(), "helper.sock")
	server, err := listenSocketAuth(m, path, authorize)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	return m, server, path
}

func roundTrip(t *testing.T, path, line string) response {
	t.Helper()
	conn, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte(line + "\n")); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var resp response
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestSocketStatusAllowed(t *testing.T) {
	_, _, path := testSocket(t, func(uint32) bool { return true })
	resp := roundTrip(t, path, `{"protocol":2,"cmd":"status"}`)
	if !resp.OK || resp.Running || resp.Protocol != protocolVersion {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestSocketRejectsUnauthorized(t *testing.T) {
	_, _, path := testSocket(t, func(uint32) bool { return false })
	conn, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, _ = conn.Write([]byte("{\"protocol\":2,\"cmd\":\"status\"}\n"))
	_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	buf := make([]byte, 1)
	if n, err := conn.Read(buf); err == nil || n > 0 {
		t.Fatalf("unauthorized connection received data: n=%d err=%v", n, err)
	}
}

func TestSocketErrors(t *testing.T) {
	_, _, path := testSocket(t, func(uint32) bool { return true })
	if resp := roundTrip(t, path, "not-json"); resp.Code != "invalid_request" {
		t.Fatalf("bad json: %+v", resp)
	}
	if resp := roundTrip(t, path, `{"protocol":1,"cmd":"connect"}`); resp.Code != "protocol_mismatch" {
		t.Fatalf("protocol mismatch: %+v", resp)
	}
	large := `{"protocol":2,"cmd":"status","profile":"` + strings.Repeat("a", maxRequestBytes) + `"}`
	if resp := roundTrip(t, path, large); resp.Code != "request_too_large" {
		t.Fatalf("oversized: %+v", resp)
	}
}

func TestSocketConcurrentStatus(t *testing.T) {
	_, _, path := testSocket(t, func(uint32) bool { return true })
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := roundTrip(t, path, `{"protocol":2,"cmd":"status"}`)
			if !resp.OK {
				t.Errorf("status failed: %+v", resp)
			}
		}()
	}
	wg.Wait()
}
