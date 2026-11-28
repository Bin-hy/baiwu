package auth

import (
	"net/url"
	"testing"

	"golang.org/x/oauth2"
)

func TestStartFlowUsesRedirectAndSubject(t *testing.T) {
	service := &OIDCService{
		oauth: &oauth2.Config{
			ClientID:    "test-client",
			RedirectURL: "http://127.0.0.1:53682/callback",
			Endpoint:    oauth2.Endpoint{AuthURL: "https://idp.example.com/authorize"},
			Scopes:      []string{"openid"},
		},
		pending: map[string]pendingFlow{},
	}
	raw, state, err := service.StartFlow("https://binerp.example.com/admin/api/oidc/callback", "admin-1")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Query().Get("redirect_uri") != "https://binerp.example.com/admin/api/oidc/callback" {
		t.Fatalf("unexpected redirect_uri: %s", parsed.Query().Get("redirect_uri"))
	}
	if parsed.Query().Get("state") != state || parsed.Query().Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected authorize url: %s", raw)
	}
	flow, ok := service.pending[state]
	if !ok || flow.Subject != "admin-1" || flow.RedirectURL != "https://binerp.example.com/admin/api/oidc/callback" {
		t.Fatalf("unexpected pending flow: %+v", flow)
	}
}
