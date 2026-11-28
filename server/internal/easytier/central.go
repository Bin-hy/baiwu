package easytier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/binhy/binerp/server/internal/store"
)

// CentralHTTP issues credentials through easytier-web 2.7 central mode.
// The service account session is held in memory and renewed on a 401.
type CentralHTTP struct {
	baseURL    *url.URL
	username   string
	password   string
	httpClient *http.Client

	mu         sync.Mutex
	loggedIn   bool
	networkIDs map[string]string
	networksAt time.Time
	networkTTL time.Duration
}

func NewCentralHTTP(baseURL, username, password string) (*CentralHTTP, error) {
	parsed, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("invalid EASYTIER_CENTRAL_URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("EASYTIER_CENTRAL_URL must use http or https")
	}
	if strings.TrimSpace(username) == "" || password == "" {
		return nil, fmt.Errorf("central username and password are required")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &CentralHTTP{
		baseURL:    parsed,
		username:   strings.TrimSpace(username),
		password:   password,
		httpClient: &http.Client{Jar: jar, Timeout: 25 * time.Second},
		networkIDs: map[string]string{},
		networkTTL: 5 * time.Minute,
	}, nil
}

func (c *CentralHTTP) IssueCredential(ctx context.Context, network store.Network, req IssueRequest) (IssuedCredential, error) {
	if !credentialIDPattern.MatchString(req.CredentialID) {
		return IssuedCredential{}, fmt.Errorf("invalid credential id")
	}
	ttl := req.TTL
	if ttl <= 0 {
		ttl = CredentialTTL
	}
	if ttl > 365*24*time.Hour {
		return IssuedCredential{}, fmt.Errorf("credential ttl exceeds 365 days")
	}
	networkID, err := c.networkID(ctx, network.NetworkName)
	if err != nil {
		return IssuedCredential{}, err
	}
	body := map[string]any{
		"ttl_seconds":   int64(ttl.Seconds()),
		"credential_id": req.CredentialID,
		"reusable":      false,
	}
	var response struct {
		CredentialID     string `json:"credential_id"`
		CredentialSecret string `json:"credential_secret"`
		ExpiryUnix       int64  `json:"expiry_unix"`
	}
	path := fmt.Sprintf("/api/v1/networks/%s/credentials", url.PathEscape(networkID))
	if err := c.requestJSON(ctx, http.MethodPost, path, body, &response); err != nil {
		return IssuedCredential{}, err
	}
	if response.CredentialSecret == "" {
		return IssuedCredential{}, fmt.Errorf("central API returned an empty credential secret")
	}
	if response.ExpiryUnix == 0 {
		response.ExpiryUnix = time.Now().Add(ttl).Unix()
	}
	return IssuedCredential{
		ID:        req.CredentialID,
		Secret:    response.CredentialSecret,
		ExpiresAt: response.ExpiryUnix,
	}, nil
}

func (c *CentralHTTP) RevokeCredential(ctx context.Context, network store.Network, credentialID string) error {
	if !credentialIDPattern.MatchString(credentialID) {
		return fmt.Errorf("invalid credential id")
	}
	networkID, err := c.networkID(ctx, network.NetworkName)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v1/networks/%s/credentials/%s",
		url.PathEscape(networkID), url.PathEscape(credentialID))
	resp, err := c.request(ctx, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return centralResponseError(resp)
}

func (c *CentralHTTP) networkID(ctx context.Context, networkName string) (string, error) {
	c.mu.Lock()
	if id, ok := c.networkIDs[networkName]; ok && time.Since(c.networksAt) < c.networkTTL {
		c.mu.Unlock()
		return id, nil
	}
	c.mu.Unlock()

	var response struct {
		Networks []struct {
			NetworkID   string `json:"network_id"`
			NetworkName string `json:"network_name"`
		} `json:"networks"`
	}
	if err := c.requestJSON(ctx, http.MethodGet, "/api/v1/networks", nil, &response); err != nil {
		return "", err
	}
	ids := make(map[string]string, len(response.Networks))
	for _, network := range response.Networks {
		if network.NetworkID != "" && network.NetworkName != "" {
			ids[network.NetworkName] = network.NetworkID
		}
	}
	c.mu.Lock()
	c.networkIDs = ids
	c.networksAt = time.Now()
	c.mu.Unlock()
	id, ok := ids[networkName]
	if !ok {
		return "", fmt.Errorf("central network %q not found", networkName)
	}
	return id, nil
}

func (c *CentralHTTP) requestJSON(ctx context.Context, method, path string, body any, target any) error {
	resp, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return centralResponseError(resp)
	}
	if target == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(target); err != nil {
		return fmt.Errorf("decode central API response: %w", err)
	}
	return nil
}

func (c *CentralHTTP) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	for attempt := 0; attempt < 2; attempt++ {
		if err := c.ensureSession(ctx); err != nil {
			return nil, err
		}
		resp, err := c.requestOnce(ctx, method, path, body)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			resp.Body.Close()
			c.mu.Lock()
			c.loggedIn = false
			c.mu.Unlock()
			continue
		}
		return resp, nil
	}
	return nil, fmt.Errorf("central API authentication failed")
}

func (c *CentralHTTP) requestOnce(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	endpoint := *c.baseURL
	endpoint.Path = strings.TrimRight(c.baseURL.Path, "/") + path
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.httpClient.Do(req)
}

func (c *CentralHTTP) ensureSession(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loggedIn {
		return nil
	}
	payload, err := json.Marshal(map[string]string{
		"username": c.username,
		"password": c.password,
	})
	if err != nil {
		return err
	}
	endpoint := *c.baseURL
	endpoint.Path = strings.TrimRight(c.baseURL.Path, "/") + "/api/v1/auth/login"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("central login request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("central login failed: %w", centralResponseError(resp))
	}
	if len(c.httpClient.Jar.Cookies(&endpoint)) == 0 {
		return fmt.Errorf("central login returned no session cookie")
	}
	c.loggedIn = true
	return nil
}

func centralResponseError(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<10))
	var payload struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &payload)
	if payload.Message != "" {
		return fmt.Errorf("central API HTTP %d: %s", resp.StatusCode, payload.Message)
	}
	return fmt.Errorf("central API HTTP %d", resp.StatusCode)
}
