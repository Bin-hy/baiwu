package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/binhy/binerp/server/internal/store"
)

type networkRequest struct {
	DisplayName *string   `json:"display_name"`
	NetworkName *string   `json:"network_name"`
	PeerURLs    *[]string `json:"peer_urls"`
	AdminSSH    *string   `json:"admin_ssh"`
	AdminCLI    *string   `json:"admin_cli"`
	GroupName   *string   `json:"group_name"`
	CIDR        *string   `json:"cidr"`
	PoolStart   *string   `json:"pool_start"`
	PoolEnd     *string   `json:"pool_end"`
	ReadyAddr   *string   `json:"ready_addr"`
	Enabled     *bool     `json:"enabled"`
}

func (s *Server) adminListNetworks(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requireAdmin(w, r, false); !ok {
		return
	}
	networks, err := s.networks.List(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	out := make([]map[string]any, 0, len(networks))
	for _, n := range networks {
		out = append(out, networkView(n))
	}
	writeJSON(w, http.StatusOK, map[string]any{"networks": out})
}

func (s *Server) adminGetNetwork(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requireAdmin(w, r, false); !ok {
		return
	}
	n, err := s.store.NetworkByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "network not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"network": networkView(n)})
}

func (s *Server) adminCreateNetwork(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	var req networkRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}
	n, err := req.toNetwork(store.Network{Enabled: true})
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	created, err := s.networks.Create(r.Context(), n)
	if err != nil {
		s.audit(r, admin, "network.create", "network", "new", "", "failed", map[string]any{"error": err.Error()})
		writeError(w, http.StatusBadRequest, "invalid_network", err.Error())
		return
	}
	s.audit(r, admin, "network.create", "network", created.ID, created.ID, "success", map[string]any{"network_name": created.NetworkName})
	writeJSON(w, http.StatusCreated, map[string]any{"network": networkView(created)})
}

func (s *Server) adminUpdateNetwork(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	existing, err := s.store.NetworkByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "network not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	var req networkRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}
	updated, err := req.toNetwork(existing)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	updated.ID = id
	result, err := s.networks.Update(r.Context(), updated)
	if err != nil {
		s.audit(r, admin, "network.update", "network", id, id, "failed", map[string]any{"error": err.Error()})
		writeError(w, http.StatusBadRequest, "invalid_network", err.Error())
		return
	}
	s.audit(r, admin, "network.update", "network", id, id, "success", map[string]any{"network_name": result.NetworkName, "enabled": result.Enabled})
	writeJSON(w, http.StatusOK, map[string]any{"network": networkView(result)})
}

func (s *Server) adminDeleteNetwork(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	id := r.PathValue("id")
	err := s.store.DeleteNetwork(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "network not found")
		return
	}
	if errors.Is(err, store.ErrNetworkInUse) {
		writeError(w, http.StatusConflict, "network_in_use", "network has devices")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	s.audit(r, admin, "network.delete", "network", id, id, "success", nil)
	w.WriteHeader(http.StatusNoContent)
}

func (req networkRequest) toNetwork(base store.Network) (store.Network, error) {
	if req.DisplayName != nil {
		base.DisplayName = *req.DisplayName
	}
	if req.NetworkName != nil {
		base.NetworkName = *req.NetworkName
	}
	if req.PeerURLs != nil {
		raw, err := json.Marshal(*req.PeerURLs)
		if err != nil {
			return store.Network{}, err
		}
		base.PeerURLs = string(raw)
	}
	if req.AdminSSH != nil {
		base.AdminSSH = *req.AdminSSH
	}
	if req.AdminCLI != nil {
		base.AdminCLI = *req.AdminCLI
	}
	if req.GroupName != nil {
		base.GroupName = *req.GroupName
	}
	if req.CIDR != nil {
		base.CIDR = *req.CIDR
	}
	if req.PoolStart != nil {
		base.PoolStart = *req.PoolStart
	}
	if req.PoolEnd != nil {
		base.PoolEnd = *req.PoolEnd
	}
	if req.ReadyAddr != nil {
		base.ReadyAddr = *req.ReadyAddr
	}
	if req.Enabled != nil {
		base.Enabled = *req.Enabled
	}
	return base, nil
}

func networkView(n store.Network) map[string]any {
	var peers []string
	_ = json.Unmarshal([]byte(n.PeerURLs), &peers)
	return map[string]any{
		"id":           n.ID,
		"display_name": n.DisplayName,
		"network_name": n.NetworkName,
		"peer_urls":    peers,
		"admin_ssh":    n.AdminSSH,
		"admin_cli":    n.AdminCLI,
		"group_name":   n.GroupName,
		"cidr":         n.CIDR,
		"pool_start":   n.PoolStart,
		"pool_end":     n.PoolEnd,
		"ready_addr":   n.ReadyAddr,
		"enabled":      n.Enabled,
		"created_at":   n.CreatedAt,
		"updated_at":   n.UpdatedAt,
	}
}
