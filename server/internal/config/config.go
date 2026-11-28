package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv                string
	AppBaseURL            string
	HTTPAddr              string
	DBPath                string
	OIDCIssuer            string
	OIDCClientID          string
	OIDCClientSecret      string
	OIDCMacRedirect       string
	OIDCAdminRedirect     string
	OIDCScopes            []string
	AdminSeedUsername     string
	AdminSeedPasswordHash string
	DefaultNetworkID      string
	ProfileKeyPath        string
	AuditRetentionDays    int
	EasyTierCentralURL    string
	EasyTierCentralUser   string
	EasyTierCentralPass   string
	ClientUpdateFeed      string
	ClientUpdateAssetName string
	ClientMinVersion      string

	AdminSessionTTLHours int
	UserSessionTTLHours  int
	CookieSecure         bool
}

func Load() (*Config, error) {
	appEnv := env("APP_ENV", "dev")
	baseURL := strings.TrimRight(env("APP_BASE_URL", "http://127.0.0.1:8080"), "/")
	cfg := &Config{
		AppEnv:                appEnv,
		AppBaseURL:            baseURL,
		HTTPAddr:              env("HTTP_ADDR", "127.0.0.1:8080"),
		DBPath:                env("DB_PATH", "data/binerp.db"),
		OIDCIssuer:            os.Getenv("OIDC_ISSUER_URL"),
		OIDCClientID:          os.Getenv("OIDC_CLIENT_ID"),
		OIDCClientSecret:      os.Getenv("OIDC_CLIENT_SECRET"),
		OIDCMacRedirect:       env("OIDC_MAC_REDIRECT_URL", "http://127.0.0.1:53682/callback"),
		OIDCAdminRedirect:     env("OIDC_ADMIN_REDIRECT_URL", baseURL+"/admin/api/oidc/callback"),
		OIDCScopes:            strings.Fields(env("OIDC_SCOPES", "openid profile email")),
		AdminSeedUsername:     env("ADMIN_SEED_USERNAME", "admin"),
		AdminSeedPasswordHash: os.Getenv("ADMIN_SEED_PASSWORD_HASH"),
		DefaultNetworkID:      os.Getenv("DEFAULT_NETWORK_ID"),
		ProfileKeyPath:        env("PROFILE_KEY_PATH", "data/profile.key"),
		AuditRetentionDays:    envInt("AUDIT_RETENTION_DAYS", 90),
		EasyTierCentralURL:    strings.TrimRight(strings.TrimSpace(os.Getenv("EASYTIER_CENTRAL_URL")), "/"),
		EasyTierCentralUser:   strings.TrimSpace(os.Getenv("EASYTIER_CENTRAL_USERNAME")),
		EasyTierCentralPass:   os.Getenv("EASYTIER_CENTRAL_PASSWORD"),
		ClientUpdateFeed:      strings.TrimSpace(os.Getenv("CLIENT_UPDATE_FEED")),
		ClientUpdateAssetName: env("CLIENT_UPDATE_ASSET_NAME", "BinERP-macos-universal.pkg"),
		ClientMinVersion:      strings.TrimSpace(os.Getenv("CLIENT_MIN_VERSION")),
		AdminSessionTTLHours:  envInt("ADMIN_SESSION_TTL_HOURS", 8),
		UserSessionTTLHours:   envInt("USER_SESSION_TTL_HOURS", 8),
		CookieSecure:          envBool("COOKIE_SECURE", appEnv == "prod"),
	}
	if cfg.HTTPAddr == "" || cfg.DBPath == "" {
		return nil, fmt.Errorf("HTTP_ADDR and DB_PATH are required")
	}
	if cfg.OIDCIssuer == "" || cfg.OIDCClientID == "" {
		return nil, fmt.Errorf("OIDC_ISSUER_URL and OIDC_CLIENT_ID are required")
	}
	if cfg.OIDCMacRedirect == "" || cfg.OIDCAdminRedirect == "" {
		return nil, fmt.Errorf("OIDC redirects are required")
	}
	centralValues := 0
	for _, value := range []string{cfg.EasyTierCentralURL, cfg.EasyTierCentralUser, cfg.EasyTierCentralPass} {
		if value != "" {
			centralValues++
		}
	}
	if centralValues != 0 && centralValues != 3 {
		return nil, fmt.Errorf("EASYTIER_CENTRAL_URL, EASYTIER_CENTRAL_USERNAME and EASYTIER_CENTRAL_PASSWORD must be configured together")
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o700); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.ProfileKeyPath), 0o700); err != nil {
		return nil, fmt.Errorf("create profile key dir: %w", err)
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	return value == "1" || value == "true" || value == "yes" || value == "on"
}
