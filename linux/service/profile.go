package main

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	networkNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
	deviceIDPattern    = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)
)

func normalizeBackendOrigin(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("backend origin is required")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("invalid backend origin")
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", fmt.Errorf("invalid backend origin")
	}
	port := parsed.Port()
	if port == "" {
		if scheme == "http" {
			port = "80"
		} else {
			port = "443"
		}
	}
	switch scheme {
	case "https":
	case "http":
		if !isLoopbackHost(host) {
			return "", fmt.Errorf("http backend is only allowed on loopback")
		}
	default:
		return "", fmt.Errorf("backend origin must use https or loopback http")
	}
	return scheme + "://" + net.JoinHostPort(host, port), nil
}

func isLoopbackHost(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func decodeProfilePublicKey(raw string) ([]byte, string, error) {
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(decoded) != 32 {
		return nil, "", fmt.Errorf("invalid profile public key")
	}
	return decoded, base64.StdEncoding.EncodeToString(decoded), nil
}

func validateProfile(p *profile) error {
	if p.Version != 1 {
		return fmt.Errorf("unsupported profile version")
	}
	if !networkNamePattern.MatchString(p.NetworkName) {
		return fmt.Errorf("invalid network name")
	}
	if p.CredentialSecret == "" {
		return fmt.Errorf("missing device credential")
	}
	credential, err := base64.StdEncoding.DecodeString(p.CredentialSecret)
	if err != nil || len(credential) != 32 {
		return fmt.Errorf("invalid device credential")
	}
	if !deviceIDPattern.MatchString(p.DeviceID) {
		return fmt.Errorf("invalid device id")
	}
	if len(p.PeerURLs) == 0 || len(p.PeerURLs) > 8 {
		return fmt.Errorf("invalid peer urls")
	}
	for _, raw := range p.PeerURLs {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || u.Port() == "" {
			return fmt.Errorf("invalid peer url")
		}
		switch u.Scheme {
		case "tcp", "udp", "ws", "wss", "quic", "wg":
		default:
			return fmt.Errorf("unsupported peer scheme")
		}
	}
	ip, _, err := net.ParseCIDR(p.IPv4)
	if err != nil || ip.To4() == nil {
		return fmt.Errorf("invalid ipv4")
	}
	if p.MTU == 0 {
		p.MTU = 1360
	}
	if p.MTU < 576 || p.MTU > 1500 {
		return fmt.Errorf("invalid mtu")
	}
	if p.ExpiresAt <= time.Now().Unix() {
		return fmt.Errorf("profile expired")
	}
	if p.ReadyAddr != "" {
		if _, _, err := net.SplitHostPort(p.ReadyAddr); err != nil {
			return fmt.Errorf("invalid ready address")
		}
	}
	return nil
}

func safeHostname(deviceID string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(deviceID) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	host := strings.Trim(b.String(), "-")
	if host == "" {
		host = "device"
	}
	if len(host) > 48 {
		host = host[:48]
	}
	return "baiwu-" + host
}
