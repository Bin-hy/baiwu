package easytier

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/binhy/binerp/server/internal/store"
)

type centralFake struct {
	mu             sync.Mutex
	server         *httptest.Server
	logins         int
	issues         int
	revokes        int
	unauthorized   bool
	lastTTL        int64
	lastReusable   bool
	lastCredential string
}

func newCentralFake(t *testing.T) *centralFake {
	t.Helper()
	fake := &centralFake{}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Username != "svc" || body.Password != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "invalid credentials"})
			return
		}
		fake.mu.Lock()
		fake.logins++
		fake.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "session", Path: "/", HttpOnly: true})
		_ = json.NewEncoder(w).Encode(map[string]any{})
	})
	mux.HandleFunc("/api/v1/networks", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("id"); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"networks": []map[string]any{
				{"network_id": "net-1", "network_name": "binhynet"},
			},
		})
	})
	mux.HandleFunc("/api/v1/networks/net-1/credentials", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("id"); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fake.mu.Lock()
		if fake.unauthorized {
			fake.unauthorized = false
			fake.mu.Unlock()
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fake.issues++
		var body struct {
			TTL        int64  `json:"ttl_seconds"`
			Reusable   bool   `json:"reusable"`
			Credential string `json:"credential_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		fake.lastTTL = body.TTL
		fake.lastReusable = body.Reusable
		fake.lastCredential = body.Credential
		fake.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"credential_id":     body.Credential,
			"credential_secret": "secret-value",
			"expiry_unix":       time.Now().Add(time.Hour).Unix(),
			"reusable":          false,
		})
	})
	mux.HandleFunc("/api/v1/networks/net-1/credentials/", func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie("id"); err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodDelete {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		fake.mu.Lock()
		fake.revokes++
		fake.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	fake.server = httptest.NewServer(mux)
	t.Cleanup(fake.server.Close)
	return fake
}

func TestCentralHTTPIssueAndRevoke(t *testing.T) {
	fake := newCentralFake(t)
	client, err := NewCentralHTTP(fake.server.URL, "svc", "secret")
	if err != nil {
		t.Fatal(err)
	}
	network := store.Network{NetworkName: "binhynet"}
	issued, err := client.IssueCredential(context.Background(), network, IssueRequest{
		CredentialID: "dev-test-1",
		Group:        "ignored-by-central-api",
		TTL:          2 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if issued.Secret != "secret-value" || issued.ExpiresAt == 0 {
		t.Fatalf("unexpected credential: %+v", issued)
	}
	fake.mu.Lock()
	logins, issues, ttl, reusable, credential := fake.logins, fake.issues, fake.lastTTL, fake.lastReusable, fake.lastCredential
	fake.mu.Unlock()
	if logins != 1 || issues != 1 || ttl != 7200 || reusable || credential != "dev-test-1" {
		t.Fatalf("unexpected request: logins=%d issues=%d ttl=%d reusable=%v credential=%q", logins, issues, ttl, reusable, credential)
	}
	if err := client.RevokeCredential(context.Background(), network, "dev-test-1"); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	revokes := fake.revokes
	fake.mu.Unlock()
	if revokes != 1 {
		t.Fatalf("revokes=%d", revokes)
	}
}

func TestCentralHTTPReloginOnUnauthorized(t *testing.T) {
	fake := newCentralFake(t)
	fake.unauthorized = true
	client, err := NewCentralHTTP(fake.server.URL, "svc", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.IssueCredential(context.Background(), store.Network{NetworkName: "binhynet"}, IssueRequest{
		CredentialID: "dev-test-2", TTL: time.Hour,
	}); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	logins, issues := fake.logins, fake.issues
	fake.mu.Unlock()
	if logins != 2 || issues != 1 {
		t.Fatalf("logins=%d issues=%d, want 2/1", logins, issues)
	}
}

func TestCentralHTTPUnknownNetwork(t *testing.T) {
	fake := newCentralFake(t)
	client, err := NewCentralHTTP(fake.server.URL, "svc", "secret")
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.IssueCredential(context.Background(), store.Network{NetworkName: "missing"}, IssueRequest{
		CredentialID: "dev-test-3", TTL: time.Hour,
	})
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected missing network error, got %v", err)
	}
}
