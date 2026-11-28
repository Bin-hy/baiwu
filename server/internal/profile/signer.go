package profile

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type Profile struct {
	Version          int      `json:"version"`
	DeviceID         string   `json:"device_id"`
	NetworkName      string   `json:"network_name"`
	CredentialSecret string   `json:"credential_secret"`
	PeerURLs         []string `json:"peer_urls"`
	IPv4             string   `json:"ipv4"`
	MTU              int      `json:"mtu"`
	ReadyAddr        string   `json:"ready_addr"`
	ExpiresAt        int64    `json:"expires_at"`
}

type Envelope struct {
	Cmd       string `json:"cmd"`
	Profile   string `json:"profile"`
	Signature string `json:"signature"`
}

type Signer struct {
	private ed25519.PrivateKey
}

func Load(path string) (*Signer, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, err
	}
	switch len(decoded) {
	case ed25519.SeedSize:
		return &Signer{private: ed25519.NewKeyFromSeed(decoded)}, nil
	case ed25519.PrivateKeySize:
		return &Signer{private: ed25519.PrivateKey(decoded)}, nil
	default:
		return nil, fmt.Errorf("invalid profile private key length")
	}
}

func Generate(path string) (string, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	encoded := base64.StdEncoding.EncodeToString(private.Seed())
	if err := os.WriteFile(path, []byte(encoded+"\n"), 0o600); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(private.Public().(ed25519.PublicKey)), nil
}

func (s *Signer) PublicKey() string {
	return base64.StdEncoding.EncodeToString(s.private.Public().(ed25519.PublicKey))
}

func (s *Signer) Sign(p Profile) (Envelope, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return Envelope{}, err
	}
	signature := ed25519.Sign(s.private, raw)
	return Envelope{
		Cmd:       "connect",
		Profile:   base64.StdEncoding.EncodeToString(raw),
		Signature: base64.StdEncoding.EncodeToString(signature),
	}, nil
}
