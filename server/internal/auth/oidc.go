package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

type OIDCClaims struct {
	Sub      string
	Username string
	Email    string
}

type pendingFlow struct {
	Nonce       string
	Verifier    string
	RedirectURL string
	Subject     string
	Created     time.Time
}

type FlowContext struct {
	Subject string
}

type OIDCService struct {
	provider *oidc.Provider
	verifier *oidc.IDTokenVerifier
	oauth    *oauth2.Config
	mu       sync.Mutex
	pending  map[string]pendingFlow
}

func NewOIDC(ctx context.Context, issuer, clientID, clientSecret, redirect string, scopes []string) (*OIDCService, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("oidc discovery: %w", err)
	}
	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &OIDCService{
		provider: provider,
		verifier: provider.Verifier(&oidc.Config{ClientID: clientID}),
		oauth: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirect,
			Endpoint:     endpoint,
			Scopes:       scopes,
		},
		pending: map[string]pendingFlow{},
	}, nil
}

func (s *OIDCService) Start() (string, string, error) {
	return s.StartFlow("", "")
}

func (s *OIDCService) StartFlow(redirectURL, subject string) (string, string, error) {
	state, err := RandomToken(32)
	if err != nil {
		return "", "", err
	}
	nonce, err := RandomToken(32)
	if err != nil {
		return "", "", err
	}
	verifier, err := RandomToken(32)
	if err != nil {
		return "", "", err
	}
	challenge := base64.RawURLEncoding.EncodeToString(sha256Sum([]byte(verifier)))
	now := time.Now()
	s.mu.Lock()
	for key, flow := range s.pending {
		if now.Sub(flow.Created) > 10*time.Minute {
			delete(s.pending, key)
		}
	}
	s.pending[state] = pendingFlow{
		Nonce: nonce, Verifier: verifier, RedirectURL: redirectURL,
		Subject: subject, Created: now,
	}
	s.mu.Unlock()
	oauth := *s.oauth
	if redirectURL != "" {
		oauth.RedirectURL = redirectURL
	}
	url := oauth.AuthCodeURL(state,
		oauth2.SetAuthURLParam("nonce", nonce),
		oauth2.SetAuthURLParam("code_challenge", challenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	)
	return url, state, nil
}

func (s *OIDCService) Exchange(ctx context.Context, code, state string) (OIDCClaims, error) {
	claims, _, err := s.ExchangeFlow(ctx, code, state)
	return claims, err
}

func (s *OIDCService) ExchangeFlow(ctx context.Context, code, state string) (OIDCClaims, FlowContext, error) {
	s.mu.Lock()
	flow, ok := s.pending[state]
	delete(s.pending, state)
	s.mu.Unlock()
	if !ok || time.Since(flow.Created) > 10*time.Minute {
		return OIDCClaims{}, FlowContext{}, fmt.Errorf("invalid state")
	}
	oauth := *s.oauth
	if flow.RedirectURL != "" {
		oauth.RedirectURL = flow.RedirectURL
	}
	token, err := oauth.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", flow.Verifier))
	if err != nil {
		return OIDCClaims{}, FlowContext{}, fmt.Errorf("code exchange: %w", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return OIDCClaims{}, FlowContext{}, fmt.Errorf("missing id_token")
	}
	idToken, err := s.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return OIDCClaims{}, FlowContext{}, fmt.Errorf("verify id_token: %w", err)
	}
	var claims struct {
		Sub               string `json:"sub"`
		PreferredUsername string `json:"preferred_username"`
		Email             string `json:"email"`
		Nonce             string `json:"nonce"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return OIDCClaims{}, FlowContext{}, fmt.Errorf("decode claims: %w", err)
	}
	if claims.Nonce != flow.Nonce || claims.Sub == "" {
		return OIDCClaims{}, FlowContext{}, fmt.Errorf("invalid claims")
	}
	username := claims.PreferredUsername
	if username == "" {
		username = claims.Email
	}
	if username == "" {
		username = claims.Sub
	}
	return OIDCClaims{Sub: claims.Sub, Username: username, Email: claims.Email}, FlowContext{Subject: flow.Subject}, nil
}

func (s *OIDCService) AuthURLForTest() string { return s.oauth.RedirectURL }

func sha256Sum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}
