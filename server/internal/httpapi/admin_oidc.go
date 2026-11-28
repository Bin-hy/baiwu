package httpapi

import (
	"errors"
	"net"
	"net/http"

	"github.com/binhy/binerp/server/internal/store"
)

func (s *Server) adminOIDCStart(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		writeError(w, http.StatusServiceUnavailable, "oidc_unavailable", "OIDC is not configured")
		return
	}
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	if !s.limiter.Allow("admin-oidc-start:" + admin.ID) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
		return
	}
	authorizeURL, _, err := s.oidc.StartFlow(s.cfg.OIDCAdminRedirect, admin.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "oidc_error", "cannot start OIDC binding")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"authorize_url": authorizeURL})
}

func (s *Server) adminOIDCCallback(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		redirectAdminOIDC(w, r, "", "oidc_unavailable")
		return
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !s.limiter.Allow("admin-oidc-callback:" + host) {
		redirectAdminOIDC(w, r, "", "rate_limited")
		return
	}
	admin, _, err := s.loadAdminSession(r)
	if err != nil {
		redirectAdminOIDC(w, r, "", "session_expired")
		return
	}
	if admin.MustChangePassword {
		redirectAdminOIDC(w, r, "", "password_change_required")
		return
	}
	query := r.URL.Query()
	if query.Get("error") != "" {
		redirectAdminOIDC(w, r, "", "idp_denied")
		return
	}
	code, state := query.Get("code"), query.Get("state")
	if code == "" || state == "" {
		redirectAdminOIDC(w, r, "", "invalid_callback")
		return
	}
	claims, flow, err := s.oidc.ExchangeFlow(r.Context(), code, state)
	if err != nil || flow.Subject != admin.ID {
		redirectAdminOIDC(w, r, "", "oidc_failed")
		return
	}
	if err := s.store.BindAdminOIDC(r.Context(), admin.ID, claims.Sub); err != nil {
		if errors.Is(err, store.ErrOIDCAlreadyBound) {
			redirectAdminOIDC(w, r, "", "already_bound")
			return
		}
		redirectAdminOIDC(w, r, "", "bind_failed")
		return
	}
	s.audit(r, admin, "admin.oidc.bind", "admin", admin.ID, "", "success", map[string]any{"oidc_sub": claims.Sub})
	redirectAdminOIDC(w, r, "bound", "")
}

func (s *Server) adminOIDCUnbind(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, false)
	if !ok {
		return
	}
	if admin.OIDCSub == nil {
		writeError(w, http.StatusConflict, "not_bound", "no OIDC identity is bound")
		return
	}
	sub := *admin.OIDCSub
	if err := s.store.SetAdminOIDC(r.Context(), admin.ID, nil); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	s.audit(r, admin, "admin.oidc.unbind", "admin", admin.ID, "", "success", map[string]any{"oidc_sub": sub})
	w.WriteHeader(http.StatusNoContent)
}

func redirectAdminOIDC(w http.ResponseWriter, r *http.Request, result, failure string) {
	target := "/admin/settings"
	if failure != "" {
		target += "?oidc_error=" + failure
	} else if result != "" {
		target += "?oidc=" + result
	}
	http.Redirect(w, r, target, http.StatusFound)
}
