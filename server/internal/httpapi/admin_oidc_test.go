package httpapi

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/config"
	"github.com/binhy/binerp/server/internal/store"
)

type fakeIDP struct {
	server *httptest.Server
	issuer string
	key    *rsa.PrivateKey
	mu     sync.Mutex
	nonces map[string]string
}

func newFakeIDP(t *testing.T) *fakeIDP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	idp := &fakeIDP{key: key, nonces: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"issuer":                                idp.issuer,
			"authorization_endpoint":                idp.issuer + "/authorize",
			"token_endpoint":                        idp.issuer + "/token",
			"jwks_uri":                              idp.issuer + "/jwks",
			"response_types_supported":              []string{"code"},
			"subject_types_supported":               []string{"public"},
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA", "kid": "test", "use": "sig", "alg": "RS256",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
			}},
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		idp.mu.Lock()
		nonce := idp.nonces[r.FormValue("code")]
		idp.mu.Unlock()
		token, err := idp.signIDToken(nonce)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token": "test-access-token", "token_type": "Bearer",
			"expires_in": 300, "id_token": token,
		})
	})
	idp.server = httptest.NewServer(mux)
	idp.issuer = idp.server.URL
	t.Cleanup(idp.server.Close)
	return idp
}

func (f *fakeIDP) signIDToken(nonce string) (string, error) {
	header := map[string]any{"alg": "RS256", "kid": "test", "typ": "JWT"}
	claims := map[string]any{
		"iss": f.issuer, "aud": "test-client", "sub": "admin-sub",
		"preferred_username": "admin-oidc", "email": "admin@example.com",
		"nonce": nonce, "exp": time.Now().Add(5 * time.Minute).Unix(),
		"iat": time.Now().Unix(),
	}
	headerJSON, _ := json.Marshal(header)
	claimsJSON, _ := json.Marshal(claims)
	input := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)
	digest := sha256.Sum256([]byte(input))
	signature, err := rsa.SignPKCS1v15(rand.Reader, f.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func TestAdminOIDCBindAndUnbind(t *testing.T) {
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
	admin, _ := db.AdminByUsername(context.Background(), "admin")
	if err := db.UpdateAdminPassword(context.Background(), admin.ID, hash); err != nil {
		t.Fatal(err)
	}

	idp := newFakeIDP(t)
	oidcService, err := auth.NewOIDC(context.Background(), idp.issuer, "test-client", "secret",
		"http://127.0.0.1:53682/callback", []string{"openid", "profile", "email"})
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		AdminSessionTTLHours: 8, UserSessionTTLHours: 8, CookieSecure: false,
		OIDCAdminRedirect: "http://127.0.0.1:18080/admin/api/oidc/callback",
	}
	ts := httptest.NewServer(NewWithDeps(cfg, db, Deps{OIDC: oidcService}).Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	csrf := login(t, ts, client)

	resp, err := client.Get(ts.URL + "/admin/api/oidc/start")
	if err != nil {
		t.Fatal(err)
	}
	var start struct {
		AuthorizeURL string `json:"authorize_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&start); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || start.AuthorizeURL == "" {
		t.Fatalf("start status=%d url=%q", resp.StatusCode, start.AuthorizeURL)
	}
	authorize, err := url.Parse(start.AuthorizeURL)
	if err != nil {
		t.Fatal(err)
	}
	state := authorize.Query().Get("state")
	nonce := authorize.Query().Get("nonce")
	if state == "" || nonce == "" {
		t.Fatalf("missing state/nonce: %s", start.AuthorizeURL)
	}
	if got := authorize.Query().Get("redirect_uri"); got != cfg.OIDCAdminRedirect {
		t.Fatalf("redirect_uri = %q", got)
	}
	idp.mu.Lock()
	idp.nonces["code-1"] = nonce
	idp.mu.Unlock()

	noRedirect := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	callback, err := http.NewRequest(http.MethodGet,
		ts.URL+"/admin/api/oidc/callback?code=code-1&state="+url.QueryEscape(state), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err = noRedirect.Do(callback)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/admin/settings?oidc=bound" {
		t.Fatalf("callback status=%d location=%q", resp.StatusCode, resp.Header.Get("Location"))
	}

	bound, err := db.AdminByID(context.Background(), admin.ID)
	if err != nil || bound.OIDCSub == nil || *bound.OIDCSub != "admin-sub" {
		t.Fatalf("binding not persisted: %+v %v", bound, err)
	}
	audits, err := db.ListAudits(context.Background(), store.AuditFilter{Action: "admin.oidc.bind", Limit: 10})
	if err != nil || len(audits) != 1 {
		t.Fatalf("missing bind audit: %d %v", len(audits), err)
	}

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/oidc/unbind", bytes.NewReader(nil))
	req.Header.Set("X-CSRF-Token", csrf)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unbind status=%d", resp.StatusCode)
	}
	unbound, _ := db.AdminByID(context.Background(), admin.ID)
	if unbound.OIDCSub != nil {
		t.Fatalf("binding not removed: %+v", unbound.OIDCSub)
	}
}
