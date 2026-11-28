package httpapi

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/store"
	"github.com/google/uuid"
)

type macAuthCallbackRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}

type deviceRegisterRequest struct {
	DeviceID  string `json:"device_id"`
	PublicKey string `json:"public_key"`
	Platform  string `json:"platform"`
	Name      string `json:"name"`
}

func (s *Server) macAuthStart(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		writeError(w, http.StatusServiceUnavailable, "oidc_unavailable", "OIDC is not configured")
		return
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !s.limiter.Allow("mac-auth-start:" + host) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
		return
	}
	authorizeURL, state, err := s.oidc.Start()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "oidc_error", "cannot start login")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"authorize_url": authorizeURL, "state": state})
}

func (s *Server) macAuthCallback(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		writeError(w, http.StatusServiceUnavailable, "oidc_unavailable", "OIDC is not configured")
		return
	}
	var req macAuthCallbackRequest
	if err := decodeJSON(r, &req); err != nil || req.Code == "" || req.State == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "code and state are required")
		return
	}
	claims, err := s.oidc.Exchange(r.Context(), req.Code, req.State)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "oidc_failed", "login failed")
		return
	}
	user, err := s.store.UpsertUserByOIDC(r.Context(), claims.Sub, claims.Username, claims.Email)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	if user.Status != "active" {
		writeError(w, http.StatusForbidden, "user_disabled", "user is disabled")
		return
	}
	token, err := auth.RandomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	expiresAt := time.Now().Add(time.Duration(s.cfg.UserSessionTTLHours) * time.Hour)
	if err := s.store.CreateUserSession(r.Context(), user.ID, auth.HashToken(token), expiresAt.Unix()); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expires_at": expiresAt.Unix(),
		"user":       userView(user),
	})
}

func (s *Server) macLogout(w http.ResponseWriter, r *http.Request) {
	token := bearerToken(r)
	if token != "" {
		_ = s.store.RevokeUserSession(r.Context(), auth.HashToken(token))
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) macRegisterDevice(w http.ResponseWriter, r *http.Request) {
	user, _, ok := s.authenticateUser(w, r)
	if !ok {
		return
	}
	var req deviceRegisterRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}
	if err := auth.ValidateDevicePublicKey(req.PublicKey); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_device_key", err.Error())
		return
	}
	platform := strings.TrimSpace(req.Platform)
	if platform == "" {
		platform = "macos"
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Mac"
	}
	existing, err := s.store.DeviceByUserPublicKey(r.Context(), user.ID, req.PublicKey)
	if err == nil {
		if existing.NetworkID == nil {
			if n, ok := s.defaultNetwork(r.Context()); ok {
				ip, assignErr := s.networks.AssignDeviceToNetwork(r.Context(), existing.ID, n)
				if assignErr == nil {
					existing.NetworkID = &n.ID
					existing.IPv4 = &ip
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"device": deviceView(existing)})
		return
	}
	if !errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	if deviceID == "" {
		deviceID = newDeviceID()
	}
	device, err := s.store.CreateDevice(r.Context(), store.Device{
		ID: deviceID, UserID: user.ID, PublicKey: req.PublicKey,
		Platform: platform, Name: name, Status: "active",
	})
	if err != nil {
		writeError(w, http.StatusConflict, "device_conflict", "device already exists")
		return
	}
	if n, ok := s.defaultNetwork(r.Context()); ok {
		ip, assignErr := s.networks.AssignDeviceToNetwork(r.Context(), device.ID, n)
		if assignErr != nil {
			writeError(w, http.StatusConflict, "ip_allocation_failed", assignErr.Error())
			return
		}
		device.NetworkID = &n.ID
		device.IPv4 = &ip
	}
	_ = s.store.InsertAudit(r.Context(), store.Audit{
		ActorType: "user", ActorID: user.ID, Action: "device.register",
		TargetType: "device", TargetID: device.ID, Result: "success", RequestID: requestID(r),
	})
	writeJSON(w, http.StatusCreated, map[string]any{"device": deviceView(device)})
}

func (s *Server) authenticateUser(w http.ResponseWriter, r *http.Request) (store.User, store.UserSession, bool) {
	token := bearerToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "login required")
		return store.User{}, store.UserSession{}, false
	}
	user, session, err := s.store.UserBySessionTokenHash(r.Context(), auth.HashToken(token))
	if err != nil || user.Status != "active" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "login required")
		return store.User{}, store.UserSession{}, false
	}
	return user, session, true
}

func (s *Server) defaultNetwork(ctx context.Context) (store.Network, bool) {
	if s.cfg.DefaultNetworkID != "" {
		n, err := s.store.NetworkByID(ctx, s.cfg.DefaultNetworkID)
		if err == nil && n.Enabled {
			return n, true
		}
	}
	networks, err := s.store.ListNetworks(ctx)
	if err != nil {
		return store.Network{}, false
	}
	for _, n := range networks {
		if n.Enabled {
			return n, true
		}
	}
	return store.Network{}, false
}

func bearerToken(r *http.Request) string {
	return strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer"))
}

func userView(user store.User) map[string]any {
	var lastLogin any
	if user.LastLoginAt != nil {
		lastLogin = *user.LastLoginAt
	}
	return map[string]any{
		"id": user.ID, "username": user.Username, "email": user.Email,
		"status": user.Status, "last_login_at": lastLogin,
	}
}

func deviceView(d store.Device) map[string]any {
	var networkID, ipv4, credentialID any
	if d.NetworkID != nil {
		networkID = *d.NetworkID
	}
	if d.IPv4 != nil {
		ipv4 = *d.IPv4
	}
	if d.CredentialID != nil {
		credentialID = *d.CredentialID
	}
	var expiresAt, lastSeen any
	if d.CredentialExpiresAt != nil {
		expiresAt = *d.CredentialExpiresAt
	}
	if d.LastSeenAt != nil {
		lastSeen = *d.LastSeenAt
	}
	return map[string]any{
		"id": d.ID, "user_id": d.UserID, "platform": d.Platform, "name": d.Name,
		"status": d.Status, "network_id": networkID, "ipv4": ipv4,
		"credential_id": credentialID, "credential_expires_at": expiresAt,
		"last_seen_at": lastSeen, "created_at": d.CreatedAt,
	}
}

func newDeviceID() string {
	return uuid.NewString()
}
