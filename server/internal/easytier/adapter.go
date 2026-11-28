package easytier

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/binhy/binerp/server/internal/store"
)

var credentialIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
var groupPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

const CredentialTTL = 7 * 24 * time.Hour

type IssueRequest struct {
	CredentialID string
	Group        string
	TTL          time.Duration
}

type IssuedCredential struct {
	ID        string
	Secret    string
	ExpiresAt int64
}

type Admin interface {
	IssueCredential(ctx context.Context, network store.Network, req IssueRequest) (IssuedCredential, error)
	RevokeCredential(ctx context.Context, network store.Network, credentialID string) error
}

type Runner func(ctx context.Context, host, command string) ([]byte, error)

type SSH struct {
	Timeout time.Duration
	Run     Runner
}

func NewSSH() *SSH {
	return &SSH{Timeout: 15 * time.Second, Run: runSSH}
}

func (s *SSH) IssueCredential(ctx context.Context, network store.Network, req IssueRequest) (IssuedCredential, error) {
	if !credentialIDPattern.MatchString(req.CredentialID) || !groupPattern.MatchString(req.Group) {
		return IssuedCredential{}, fmt.Errorf("invalid credential id or group")
	}
	ttl := req.TTL
	if ttl <= 0 {
		ttl = CredentialTTL
	}
	seconds := int64(ttl.Seconds())
	command := fmt.Sprintf("%s -o json credential generate --ttl %d --credential-id '%s' --groups '%s' --reusable=false",
		network.AdminCLI, seconds, req.CredentialID, req.Group)
	runCtx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	out, err := s.Run(runCtx, network.AdminSSH, command)
	if err != nil {
		return IssuedCredential{}, fmt.Errorf("ssh issue: %w", err)
	}
	var response struct {
		CredentialID     string `json:"credential_id"`
		CredentialSecret string `json:"credential_secret"`
	}
	if err := json.Unmarshal(out, &response); err != nil {
		return IssuedCredential{}, fmt.Errorf("decode credential response: %w", err)
	}
	if response.CredentialSecret == "" {
		return IssuedCredential{}, fmt.Errorf("empty credential secret")
	}
	return IssuedCredential{
		ID:        req.CredentialID,
		Secret:    response.CredentialSecret,
		ExpiresAt: time.Now().Add(ttl).Unix(),
	}, nil
}

func (s *SSH) RevokeCredential(ctx context.Context, network store.Network, credentialID string) error {
	if !credentialIDPattern.MatchString(credentialID) {
		return fmt.Errorf("invalid credential id")
	}
	command := fmt.Sprintf("%s credential revoke '%s'", network.AdminCLI, credentialID)
	runCtx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	if _, err := s.Run(runCtx, network.AdminSSH, command); err != nil {
		return fmt.Errorf("ssh revoke: %w", err)
	}
	return nil
}

func runSSH(ctx context.Context, host, command string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", host, command)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%v: %s", err, stderr.String())
	}
	return []byte(stdout.String()), nil
}
