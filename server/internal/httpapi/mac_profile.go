package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/easytier"
	"github.com/binhy/binerp/server/internal/profile"
	"github.com/binhy/binerp/server/internal/store"
)

func (s *Server) macProfilePublicKey(w http.ResponseWriter, r *http.Request) {
	if s.signer == nil {
		writeError(w, http.StatusServiceUnavailable, "profile_unavailable", "profile signer is not configured")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"public_key": s.signer.PublicKey()})
}

func (s *Server) macProfile(w http.ResponseWriter, r *http.Request) {
	user, device, ok := s.authenticateDevice(w, r, nil, false)
	if !ok {
		return
	}
	lock := s.deviceProfileLock(device.ID)
	lock.Lock()
	defer lock.Unlock()
	device, err := s.store.DeviceByID(r.Context(), device.ID)
	if err != nil {
		writeError(w, http.StatusForbidden, "device_forbidden", "device is not available")
		return
	}
	user, err = s.store.UserByID(r.Context(), user.ID)
	if err != nil || user.Status != "active" {
		writeError(w, http.StatusForbidden, "user_disabled", "user is disabled")
		return
	}
	if device.Status != "active" {
		writeError(w, http.StatusForbidden, "device_"+device.Status, "device is not active")
		return
	}
	if s.easytierAdmin == nil || s.signer == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "credential or profile service is not configured")
		return
	}
	if device.NetworkID == nil {
		writeError(w, http.StatusConflict, "network_required", "device has no network assigned")
		return
	}
	network, err := s.store.NetworkByID(r.Context(), *device.NetworkID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !network.Enabled) {
		writeError(w, http.StatusForbidden, "network_unavailable", "network is unavailable")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	if device.IPv4 == nil {
		ip, err := s.networks.AssignDeviceToNetwork(r.Context(), device.ID, network)
		if err != nil {
			writeError(w, http.StatusConflict, "ip_allocation_failed", err.Error())
			return
		}
		device.IPv4 = &ip
	}

	oldCredential := ""
	if device.CredentialID != nil {
		oldCredential = *device.CredentialID
	}
	credentialID := "dev-" + device.ID + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	record := store.Credential{
		ID: credentialID, NetworkID: network.ID, DeviceID: device.ID,
		Status: "issuing", ExpiresAt: time.Now().Add(easytier.CredentialTTL).Unix(),
	}
	if err := s.store.CreateCredential(r.Context(), record); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "cannot reserve credential")
		return
	}
	issued, err := s.easytierAdmin.IssueCredential(r.Context(), network, easytier.IssueRequest{
		CredentialID: credentialID, Group: network.GroupName, TTL: easytier.CredentialTTL,
	})
	if err != nil {
		_ = s.store.SetCredentialStatus(r.Context(), credentialID, "failed")
		_ = s.store.InsertAudit(r.Context(), store.Audit{
			ActorType: "system", ActorID: "credential", Action: "credential.issue",
			TargetType: "credential", TargetID: credentialID, NetworkID: &network.ID,
			Result: "failed", DetailJSON: `{"error":"issue_failed"}`, RequestID: requestID(r),
		})
		writeError(w, http.StatusBadGateway, "credential_issue_failed", "credential issuance failed")
		return
	}
	if err := s.store.SetCredentialStatus(r.Context(), credentialID, "active"); err != nil {
		_ = s.easytierAdmin.RevokeCredential(r.Context(), network, credentialID)
		writeError(w, http.StatusInternalServerError, "internal_error", "cannot persist credential")
		return
	}
	if err := s.store.SetDeviceCredential(r.Context(), device.ID, credentialID, issued.ExpiresAt); err != nil {
		_ = s.easytierAdmin.RevokeCredential(r.Context(), network, credentialID)
		writeError(w, http.StatusInternalServerError, "internal_error", "cannot persist device")
		return
	}
	if oldCredential != "" && oldCredential != credentialID {
		_ = s.store.SetCredentialStatus(r.Context(), oldCredential, "revoked")
		_ = s.store.InsertAudit(r.Context(), store.Audit{
			ActorType: "system", ActorID: "credential", Action: "credential.revoke",
			TargetType: "credential", TargetID: oldCredential, NetworkID: &network.ID,
			Result: "success", RequestID: requestID(r),
		})
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_ = s.easytierAdmin.RevokeCredential(ctx, network, oldCredential)
		}()
	}
	_ = s.store.UpdateDeviceLastSeen(r.Context(), device.ID)
	_ = s.store.InsertAudit(r.Context(), store.Audit{
		ActorType: "user", ActorID: user.ID, Action: "credential.issue",
		TargetType: "credential", TargetID: credentialID, NetworkID: &network.ID,
		Result: "success", RequestID: requestID(r),
	})

	var peers []string
	_ = json.Unmarshal([]byte(network.PeerURLs), &peers)
	expiresAt := time.Now().Add(time.Hour).Unix()
	envelope, err := s.signer.Sign(profile.Profile{
		Version: 1, DeviceID: device.ID, NetworkName: network.NetworkName,
		CredentialSecret: issued.Secret, PeerURLs: peers, IPv4: *device.IPv4,
		MTU: 1360, ReadyAddr: network.ReadyAddr, ExpiresAt: expiresAt,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "cannot sign profile")
		return
	}
	writeJSON(w, http.StatusOK, envelope)
}

func (s *Server) macDeviceStatus(w http.ResponseWriter, r *http.Request) {
	user, device, ok := s.authenticateDevice(w, r, nil, true)
	if !ok {
		return
	}
	_ = s.store.UpdateDeviceLastSeen(r.Context(), device.ID)
	var networkID, ipv4, credentialID any
	if device.NetworkID != nil {
		networkID = *device.NetworkID
	}
	if device.IPv4 != nil {
		ipv4 = *device.IPv4
	}
	if device.CredentialID != nil {
		credentialID = *device.CredentialID
	}
	var expiresAt any
	if device.CredentialExpiresAt != nil {
		expiresAt = *device.CredentialExpiresAt
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id": device.ID, "user_id": user.ID, "status": device.Status,
		"network_id": networkID, "ipv4": ipv4, "credential_id": credentialID,
		"credential_expires_at": expiresAt, "last_seen_at": time.Now().Unix(),
	})
}

func (s *Server) authenticateDevice(w http.ResponseWriter, r *http.Request, body []byte, allowInactive bool) (store.User, store.Device, bool) {
	user, _, ok := s.authenticateUser(w, r)
	if !ok {
		return store.User{}, store.Device{}, false
	}
	deviceID := r.Header.Get("X-Device-ID")
	if deviceID == "" {
		writeError(w, http.StatusBadRequest, "device_required", "device id is required")
		return store.User{}, store.Device{}, false
	}
	device, err := s.store.DeviceByID(r.Context(), deviceID)
	if err != nil || device.UserID != user.ID {
		writeError(w, http.StatusForbidden, "device_forbidden", "device is not bound to this user")
		return store.User{}, store.Device{}, false
	}
	if !allowInactive && device.Status != "active" {
		writeError(w, http.StatusForbidden, "device_"+device.Status, "device is not active")
		return store.User{}, store.Device{}, false
	}
	timestamp := r.Header.Get("X-Device-Timestamp")
	nonce := r.Header.Get("X-Device-Nonce")
	signature := r.Header.Get("X-Device-Signature")
	if timestamp == "" || nonce == "" || signature == "" {
		writeError(w, http.StatusUnauthorized, "signature_required", "device signature is required")
		return store.User{}, store.Device{}, false
	}
	if err := auth.VerifyDeviceRequest(device.PublicKey, r.Method, r.URL.Path, body, timestamp, nonce, signature); err != nil {
		writeError(w, http.StatusUnauthorized, "signature_invalid", err.Error())
		return store.User{}, store.Device{}, false
	}
	used, err := s.store.UseDeviceNonce(r.Context(), device.ID, nonce, time.Now().Add(10*time.Minute).Unix())
	if err != nil || !used {
		writeError(w, http.StatusUnauthorized, "replay_detected", "request replay detected")
		return store.User{}, store.Device{}, false
	}
	return user, device, true
}
