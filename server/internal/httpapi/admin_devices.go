package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/binhy/binerp/server/internal/store"
)

type deviceUpdateRequest struct {
	NetworkID *string `json:"network_id"`
	IPv4      *string `json:"ipv4"`
}

func (s *Server) adminListDevices(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requireAdmin(w, r, false); !ok {
		return
	}
	devices, err := s.store.ListDevicesAdmin(r.Context(), store.DeviceFilter{
		UserID: r.URL.Query().Get("user_id"), NetworkID: r.URL.Query().Get("network_id"),
		Status: r.URL.Query().Get("status"), Limit: queryInt(r, "limit", 200), Offset: queryInt(r, "offset", 0),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	out := make([]map[string]any, 0, len(devices))
	for _, device := range devices {
		item := deviceView(device.Device)
		item["username"] = device.Username
		item["email"] = device.Email
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (s *Server) adminUpdateDevice(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	device, err := s.store.DeviceByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "device not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	var req deviceUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}
	if req.NetworkID == nil && req.IPv4 == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "network_id or ipv4 is required")
		return
	}

	if req.NetworkID != nil && (device.NetworkID == nil || *device.NetworkID != *req.NetworkID) {
		network, err := s.store.NetworkByID(r.Context(), *req.NetworkID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && !network.Enabled) {
			writeError(w, http.StatusBadRequest, "network_unavailable", "network is unavailable")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
		oldCredential := device.CredentialID
		oldNetwork := store.Network{}
		if device.NetworkID != nil {
			oldNetwork, _ = s.store.NetworkByID(r.Context(), *device.NetworkID)
		}
		if err := s.store.ClearDeviceCredential(r.Context(), device.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
		_ = s.store.UpdateDeviceStatus(r.Context(), device.ID, "active")
		if _, err := s.networks.AssignDeviceToNetwork(r.Context(), device.ID, network); err != nil {
			writeError(w, http.StatusConflict, "ip_allocation_failed", err.Error())
			return
		}
		if oldCredential != nil && oldNetwork.ID != "" {
			s.revokeDeviceCredential(r.Context(), oldNetwork, *oldCredential)
		}
		s.audit(r, admin, "device.switch_network", "device", device.ID, network.ID, "success", map[string]any{"from": oldNetwork.ID, "to": network.ID})
	} else if req.IPv4 != nil {
		if device.NetworkID == nil {
			writeError(w, http.StatusBadRequest, "network_required", "device has no network")
			return
		}
		network, err := s.store.NetworkByID(r.Context(), *device.NetworkID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
			return
		}
		if _, err := s.networks.AssignDeviceToNetworkIP(r.Context(), device.ID, network, *req.IPv4); err != nil {
			writeError(w, http.StatusBadRequest, "ip_allocation_failed", err.Error())
			return
		}
		s.audit(r, admin, "device.update_ip", "device", device.ID, network.ID, "success", map[string]any{"ipv4": *req.IPv4})
	}
	updated, _ := s.store.DeviceByID(r.Context(), device.ID)
	writeJSON(w, http.StatusOK, map[string]any{"device": deviceView(updated)})
}

func (s *Server) adminRotateDevice(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	device, err := s.store.DeviceByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "device not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	if device.CredentialID != nil && device.NetworkID != nil {
		network, _ := s.store.NetworkByID(r.Context(), *device.NetworkID)
		s.revokeDeviceCredential(r.Context(), network, *device.CredentialID)
	}
	_ = s.store.ClearDeviceCredential(r.Context(), device.ID)
	_ = s.store.UpdateDeviceStatus(r.Context(), device.ID, "active")
	s.audit(r, admin, "device.rotate_credential", "device", device.ID, valueOrEmpty(device.NetworkID), "success", nil)
	writeJSON(w, http.StatusOK, map[string]any{"rotated": true})
}

func (s *Server) adminRevokeDevice(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	device, err := s.store.DeviceByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "device not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	if device.CredentialID != nil && device.NetworkID != nil {
		network, _ := s.store.NetworkByID(r.Context(), *device.NetworkID)
		s.revokeDeviceCredential(r.Context(), network, *device.CredentialID)
	}
	_ = s.store.ClearDeviceCredential(r.Context(), device.ID)
	_ = s.store.UpdateDeviceStatus(r.Context(), device.ID, "revoked")
	s.audit(r, admin, "device.revoke", "device", device.ID, valueOrEmpty(device.NetworkID), "success", nil)
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (s *Server) adminToggleDevice(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	device, err := s.store.DeviceByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "device not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	status := "active"
	if device.Status == "active" {
		status = "disabled"
		if device.CredentialID != nil && device.NetworkID != nil {
			network, _ := s.store.NetworkByID(r.Context(), *device.NetworkID)
			s.revokeDeviceCredential(r.Context(), network, *device.CredentialID)
		}
		_ = s.store.ClearDeviceCredential(r.Context(), device.ID)
	}
	_ = s.store.UpdateDeviceStatus(r.Context(), device.ID, status)
	s.audit(r, admin, "device.toggle", "device", device.ID, valueOrEmpty(device.NetworkID), "success", map[string]any{"status": status})
	writeJSON(w, http.StatusOK, map[string]any{"status": status})
}

func (s *Server) adminListUsers(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requireAdmin(w, r, false); !ok {
		return
	}
	users, err := s.store.ListUsers(r.Context(), queryInt(r, "limit", 200), queryInt(r, "offset", 0))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	out := make([]map[string]any, 0, len(users))
	for _, user := range users {
		out = append(out, userView(user))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out})
}

func (s *Server) adminToggleUser(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	user, err := s.store.UserByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "user not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	status := "active"
	if user.Status == "active" {
		status = "disabled"
	}
	if err := s.store.SetUserStatus(r.Context(), user.ID, status); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	if status == "disabled" {
		_ = s.store.RevokeUserSessionsForUser(r.Context(), user.ID)
		_ = s.store.SetDevicesStatusForUser(r.Context(), user.ID, "disabled")
		devices, _ := s.store.ListDevices(r.Context(), store.DeviceFilter{UserID: user.ID, Limit: 500})
		for _, device := range devices {
			if device.CredentialID != nil && device.NetworkID != nil {
				network, _ := s.store.NetworkByID(r.Context(), *device.NetworkID)
				s.revokeDeviceCredential(r.Context(), network, *device.CredentialID)
			}
			_ = s.store.ClearDeviceCredential(r.Context(), device.ID)
		}
	} else {
		_ = s.store.SetDevicesStatusForUser(r.Context(), user.ID, "active")
	}
	s.audit(r, admin, "user.toggle", "user", user.ID, "", "success", map[string]any{"status": status})
	writeJSON(w, http.StatusOK, map[string]any{"status": status})
}

func (s *Server) adminListAudits(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requireAdmin(w, r, false); !ok {
		return
	}
	audits, err := s.store.ListAudits(r.Context(), store.AuditFilter{
		ActorID: r.URL.Query().Get("actor_id"), Action: r.URL.Query().Get("action"),
		TargetID: r.URL.Query().Get("target_id"), From: queryInt64(r, "from", 0), To: queryInt64(r, "to", 0),
		Limit: queryInt(r, "limit", 100), Offset: queryInt(r, "offset", 0),
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"audits": audits})
}

func (s *Server) adminOverview(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requireAdmin(w, r, false); !ok {
		return
	}
	users, _ := s.store.CountUsers(r.Context())
	networks, _ := s.store.CountNetworks(r.Context())
	devices, _ := s.store.CountDevices(r.Context())
	online, _ := s.store.CountOnlineDevices(r.Context(), time.Now().Add(-2*time.Minute).Unix())
	expiring, _ := s.store.CountExpiringCredentials(r.Context(), time.Now().Add(24*time.Hour).Unix())
	writeJSON(w, http.StatusOK, map[string]any{
		"users": users, "networks": networks, "devices": devices,
		"online": online, "expiring_credentials": expiring,
	})
}

func (s *Server) revokeDeviceCredential(ctx context.Context, network store.Network, credentialID string) {
	_ = s.store.SetCredentialStatus(ctx, credentialID, "revoked")
	if s.easytierAdmin != nil && network.ID != "" {
		if err := s.easytierAdmin.RevokeCredential(ctx, network, credentialID); err != nil {
			// Credential still expires naturally; the audit remains the source of truth.
			return
		}
	}
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func queryInt(r *http.Request, key string, fallback int) int {
	value, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return fallback
	}
	return value
}

func queryInt64(r *http.Request, key string, fallback int64) int64 {
	value, err := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	if err != nil {
		return fallback
	}
	return value
}
