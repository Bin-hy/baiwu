package httpapi

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/config"
	"github.com/binhy/binerp/server/internal/easytier"
	"github.com/binhy/binerp/server/internal/profile"
	"github.com/binhy/binerp/server/internal/store"
)

type fakeAdmin struct {
	issued  []string
	revoked []string
}

func (f *fakeAdmin) IssueCredential(ctx context.Context, network store.Network, req easytier.IssueRequest) (easytier.IssuedCredential, error) {
	f.issued = append(f.issued, req.CredentialID)
	return easytier.IssuedCredential{ID: req.CredentialID, Secret: "test-credential-secret", ExpiresAt: time.Now().Add(easytier.CredentialTTL).Unix()}, nil
}

func (f *fakeAdmin) RevokeCredential(ctx context.Context, network store.Network, credentialID string) error {
	f.revoked = append(f.revoked, credentialID)
	return nil
}

func setupMacTest(t *testing.T) (*httptest.Server, *store.Store, *ecdsa.PrivateKey, string, string) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	network, err := db.CreateNetwork(context.Background(), store.Network{
		ID: "net1", DisplayName: "Lab", NetworkName: "labnet",
		PeerURLs: `["tcp://relay.example.com:11010"]`, AdminSSH: "relay",
		AdminCLI: "/usr/local/bin/easytier-cli -p 127.0.0.1:15888", GroupName: "lab",
		CIDR: "10.10.0.0/24", PoolStart: "10.10.0.10", PoolEnd: "10.10.0.100",
		ReadyAddr: "10.10.0.1:80", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	user, err := db.UpsertUserByOIDC(context.Background(), "sub-1", "alice", "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	sessionToken := "mac-session-token"
	if err := db.CreateUserSession(context.Background(), user.ID, auth.HashToken(sessionToken), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey := base64.StdEncoding.EncodeToString(elliptic.Marshal(elliptic.P256(), key.X, key.Y))
	keyPath := filepath.Join(t.TempDir(), "profile.key")
	if _, err := profile.Generate(keyPath); err != nil {
		t.Fatal(err)
	}
	signer, err := profile.Load(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		AdminSessionTTLHours: 8, UserSessionTTLHours: 8, CookieSecure: false, DefaultNetworkID: network.ID,
	}
	handler := NewWithDeps(cfg, db, Deps{Signer: signer, EasytierAdmin: &fakeAdmin{}})
	ts := httptest.NewServer(handler.Handler())
	t.Cleanup(ts.Close)
	return ts, db, key, publicKey, sessionToken
}

func signedRequest(t *testing.T, method, path string, body []byte, publicKey string, key *ecdsa.PrivateKey, deviceID, token string) *http.Request {
	t.Helper()
	reqBody := bytes.NewReader(body)
	req, err := http.NewRequest(method, "http://placeholder"+path, reqBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	timestamp := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	nonce, err := auth.RandomToken(16)
	if err != nil {
		t.Fatal(err)
	}
	bodyHash := sha256.Sum256(body)
	message := method + "\n" + path + "\n" + base64.StdEncoding.EncodeToString(bodyHash[:]) + "\n" + timestamp + "\n" + nonce
	digest := sha256.Sum256([]byte(message))
	signature, err := ecdsa.SignASN1(rand.Reader, key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Device-ID", deviceID)
	req.Header.Set("X-Device-Timestamp", timestamp)
	req.Header.Set("X-Device-Nonce", nonce)
	req.Header.Set("X-Device-Signature", base64.StdEncoding.EncodeToString(signature))
	return req
}

func TestDeviceRegisterProfileAndDisable(t *testing.T) {
	ts, db, key, publicKey, token := setupMacTest(t)
	registerBody, _ := json.Marshal(deviceRegisterRequest{DeviceID: "dev-test-1", PublicKey: publicKey, Platform: "macos", Name: "Test Mac"})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/devices/register", bytes.NewReader(registerBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register status %d", resp.StatusCode)
	}

	profileReq := signedRequest(t, http.MethodGet, "/api/profile", nil, publicKey, key, "dev-test-1", token)
	profileReq.URL.Scheme = "http"
	profileReq.URL.Host = ts.Listener.Addr().String()
	resp, err = http.DefaultClient.Do(profileReq)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("profile status %d", resp.StatusCode)
	}
	var envelope profile.Envelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		t.Fatal(err)
	}
	rawProfile, err := base64.StdEncoding.DecodeString(envelope.Profile)
	if err != nil {
		t.Fatal(err)
	}
	var p profile.Profile
	if err := json.Unmarshal(rawProfile, &p); err != nil {
		t.Fatal(err)
	}
	if p.CredentialSecret != "test-credential-secret" || p.IPv4 == "" || p.NetworkName != "labnet" {
		t.Fatalf("unexpected profile: %+v", p)
	}
	credentials, err := db.ListCredentials(context.Background(), "", "dev-test-1", 10)
	if err != nil || len(credentials) != 1 {
		t.Fatalf("credentials: %v %v", len(credentials), err)
	}

	if err := db.UpdateDeviceStatus(context.Background(), "dev-test-1", "disabled"); err != nil {
		t.Fatal(err)
	}
	statusReq := signedRequest(t, http.MethodGet, "/api/device/status", nil, publicKey, key, "dev-test-1", token)
	statusReq.URL.Scheme = "http"
	statusReq.URL.Host = ts.Listener.Addr().String()
	resp, err = http.DefaultClient.Do(statusReq)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status should expose disabled state, got %d", resp.StatusCode)
	}

	disabledProfile := signedRequest(t, http.MethodGet, "/api/profile", nil, publicKey, key, "dev-test-1", token)
	disabledProfile.URL.Scheme = "http"
	disabledProfile.URL.Host = ts.Listener.Addr().String()
	resp, err = http.DefaultClient.Do(disabledProfile)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("disabled profile status %d", resp.StatusCode)
	}

	replay := signedRequest(t, http.MethodGet, "/api/profile", nil, publicKey, key, "dev-test-1", token)
	replay.URL.Scheme = "http"
	replay.URL.Host = ts.Listener.Addr().String()
	resp, err = http.DefaultClient.Do(replay)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("replay status %d", resp.StatusCode)
	}
}
