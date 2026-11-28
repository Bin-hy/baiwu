package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/config"
	"github.com/binhy/binerp/server/internal/store"
)

func testServer(t *testing.T, mustChange bool) (*httptest.Server, *http.Client, *store.Store) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	hash, err := auth.HashPassword("initial-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.SeedAdmin(context.Background(), "admin", hash); err != nil {
		t.Fatal(err)
	}
	if !mustChange {
		admin, _ := db.AdminByUsername(context.Background(), "admin")
		if err := db.UpdateAdminPassword(context.Background(), admin.ID, hash); err != nil {
			t.Fatal(err)
		}
	}
	cfg := &config.Config{
		AdminSessionTTLHours: 8,
		UserSessionTTLHours:  8,
		CookieSecure:         false,
	}
	handler := New(cfg, db)
	ts := httptest.NewServer(handler.Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	return ts, &http.Client{Jar: jar}, db
}

func login(t *testing.T, ts *httptest.Server, client *http.Client) string {
	t.Helper()
	body := bytes.NewBufferString(`{"username":"admin","password":"initial-password"}`)
	resp, err := client.Post(ts.URL+"/admin/api/login", "application/json", body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status %d", resp.StatusCode)
	}
	var payload struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.CSRF == "" {
		t.Fatal("missing csrf token")
	}
	return payload.CSRF
}

func createNetwork(t *testing.T, ts *httptest.Server, client *http.Client, csrf string) map[string]any {
	t.Helper()
	body := `{
		"display_name":"Lab",
		"network_name":"labnet",
		"peer_urls":["tcp://relay.example.com:11010"],
		"admin_ssh":"relay",
		"admin_cli":"/usr/local/bin/easytier-cli -p 127.0.0.1:15888",
		"group_name":"lab",
		"cidr":"10.10.0.0/24",
		"pool_start":"10.10.0.10",
		"pool_end":"10.10.0.100",
		"ready_addr":"10.10.0.1:80",
		"enabled":true
	}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/networks", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create network status %d", resp.StatusCode)
	}
	var payload struct {
		Network map[string]any `json:"network"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	return payload.Network
}

func TestAdminLoginAndCSRF(t *testing.T) {
	ts, client, _ := testServer(t, false)
	csrf := login(t, ts, client)

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/networks", bytes.NewBufferString(`{}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected csrf failure, got %d", resp.StatusCode)
	}

	network := createNetwork(t, ts, client, csrf)
	if network["network_name"] != "labnet" {
		t.Fatalf("unexpected network: %+v", network)
	}
	id, _ := network["id"].(string)
	req, _ = http.NewRequest(http.MethodDelete, ts.URL+"/admin/api/networks/"+id, nil)
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status %d", resp.StatusCode)
	}
}

func TestNetworkValidation(t *testing.T) {
	ts, client, _ := testServer(t, false)
	csrf := login(t, ts, client)
	body := `{
		"display_name":"Bad",
		"network_name":"badnet",
		"peer_urls":["tcp://relay.example.com:11010"],
		"admin_ssh":"relay",
		"admin_cli":"/usr/local/bin/easytier-cli",
		"group_name":"lab",
		"cidr":"10.20.0.0/24",
		"pool_start":"10.21.0.10",
		"pool_end":"10.21.0.100",
		"ready_addr":"10.20.0.1:80"
	}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/networks", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected invalid network, got %d", resp.StatusCode)
	}
}

func TestAdminLogoutRequiresCSRF(t *testing.T) {
	ts, client, _ := testServer(t, false)
	csrf := login(t, ts, client)

	resp, err := client.Post(ts.URL+"/admin/api/logout", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("logout without csrf status=%d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/logout", nil)
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout status=%d", resp.StatusCode)
	}
	resp, err = client.Get(ts.URL + "/admin/api/me")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session survived logout: %d", resp.StatusCode)
	}
}

func TestAdminStaticServing(t *testing.T) {
	ts, client, _ := testServer(t, false)
	resp, err := client.Get(ts.URL + "/admin/")
	if err != nil {
		t.Fatal(err)
	}
	body := make([]byte, 512)
	n, _ := resp.Body.Read(body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body[:n]), "BinERP") {
		t.Fatalf("admin root status=%d body=%q", resp.StatusCode, string(body[:n]))
	}
	if contentType := resp.Header.Get("Content-Type"); !strings.Contains(contentType, "text/html") {
		t.Fatalf("unexpected content type %q", contentType)
	}

	resp, err = client.Get(ts.URL + "/admin/dashboard")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("spa fallback status=%d", resp.StatusCode)
	}

	resp, err = client.Get(ts.URL + "/admin/assets/missing.js")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing asset status=%d", resp.StatusCode)
	}

	resp, err = client.Get(ts.URL + "/admin/api/unknown")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown admin api status=%d", resp.StatusCode)
	}
}

func TestPasswordChangeRequired(t *testing.T) {
	ts, client, _ := testServer(t, true)
	csrf := login(t, ts, client)

	resp, err := client.Get(ts.URL + "/admin/api/networks")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected password change required, got %d", resp.StatusCode)
	}

	body := `{"current_password":"initial-password","new_password":"new-password-123"}`
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/password", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("password change status %d", resp.StatusCode)
	}
}
