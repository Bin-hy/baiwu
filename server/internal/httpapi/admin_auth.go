package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/store"
)

const adminCookieName = "binerp_admin"

var errNoAdminSession = errors.New("login required")

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type passwordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !s.limiter.Allow("admin-login:" + host) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many login attempts")
		return
	}
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}
	admin, err := s.store.AdminByUsername(r.Context(), strings.TrimSpace(req.Username))
	valid := false
	if err != nil {
		_ = auth.VerifyPassword(s.dummyAdminHash, req.Password)
	} else {
		valid = admin.Status == "active" && auth.VerifyPassword(admin.PasswordHash, req.Password)
	}
	if !valid {
		_ = s.store.InsertAudit(r.Context(), store.Audit{
			ActorType: "admin", Action: "admin.login", TargetType: "admin",
			TargetID: strings.TrimSpace(req.Username), Result: "failed",
			DetailJSON: encodeDetail(map[string]any{"reason": "invalid_credentials"}), RequestID: requestID(r),
		})
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
		return
	}
	token, err := auth.RandomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	csrf, err := auth.NewCSRFToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	expiresAt := time.Now().Add(time.Duration(s.cfg.AdminSessionTTLHours) * time.Hour)
	if err := s.store.CreateAdminSession(r.Context(), admin.ID, auth.HashToken(token), csrf, expiresAt.Unix()); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	_ = s.store.UpdateAdminLogin(r.Context(), admin.ID)
	s.audit(r, admin, "admin.login", "admin", admin.ID, "", "success", nil)
	s.setAdminCookie(w, token, expiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"admin":                adminView(admin),
		"csrf_token":           csrf,
		"must_change_password": admin.MustChangePassword,
	})
}

func (s *Server) adminLogout(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, true)
	if !ok {
		return
	}
	s.audit(r, admin, "admin.logout", "admin", admin.ID, "", "success", nil)
	if cookie, err := r.Cookie(adminCookieName); err == nil {
		_ = s.store.RevokeAdminSession(r.Context(), auth.HashToken(cookie.Value))
	}
	s.clearAdminCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) adminMe(w http.ResponseWriter, r *http.Request) {
	admin, session, ok := s.requireAdmin(w, r, true)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"admin":      adminView(admin),
		"csrf_token": session.CSRFToken,
	})
}

func (s *Server) adminChangePassword(w http.ResponseWriter, r *http.Request) {
	admin, _, ok := s.requireAdmin(w, r, true)
	if !ok {
		return
	}
	var req passwordRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid request")
		return
	}
	if !auth.VerifyPassword(admin.PasswordHash, req.CurrentPassword) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "current password is incorrect")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, "weak_password", err.Error())
		return
	}
	if err := s.store.UpdateAdminPassword(r.Context(), admin.ID, hash); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
		return
	}
	s.audit(r, admin, "admin.password_change", "admin", admin.ID, "", "success", nil)
	_ = s.store.RevokeAdminSessionsForAdmin(r.Context(), admin.ID)
	s.clearAdminCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request, allowPasswordChange bool) (store.Admin, store.AdminSession, bool) {
	admin, session, err := s.loadAdminSession(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "login required")
		return store.Admin{}, store.AdminSession{}, false
	}
	if admin.MustChangePassword && !allowPasswordChange {
		writeError(w, http.StatusForbidden, "password_change_required", "change password before continuing")
		return store.Admin{}, store.AdminSession{}, false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		csrf := r.Header.Get("X-CSRF-Token")
		if csrf == "" || subtle.ConstantTimeCompare([]byte(csrf), []byte(session.CSRFToken)) != 1 {
			writeError(w, http.StatusForbidden, "csrf_failed", "invalid csrf token")
			return store.Admin{}, store.AdminSession{}, false
		}
	}
	return admin, session, true
}

func (s *Server) loadAdminSession(r *http.Request) (store.Admin, store.AdminSession, error) {
	cookie, err := r.Cookie(adminCookieName)
	if err != nil || cookie.Value == "" {
		return store.Admin{}, store.AdminSession{}, errNoAdminSession
	}
	admin, session, err := s.store.AdminBySessionTokenHash(r.Context(), auth.HashToken(cookie.Value))
	if err != nil || admin.Status != "active" {
		return store.Admin{}, store.AdminSession{}, errNoAdminSession
	}
	return admin, session, nil
}

func adminView(admin store.Admin) map[string]any {
	var oidcSub any
	if admin.OIDCSub != nil {
		oidcSub = *admin.OIDCSub
	}
	return map[string]any{
		"id":                   admin.ID,
		"username":             admin.Username,
		"oidc_sub":             oidcSub,
		"must_change_password": admin.MustChangePassword,
	}
}

func (s *Server) setAdminCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
	})
}

func (s *Server) clearAdminCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Server) audit(r *http.Request, admin store.Admin, action, targetType, targetID, networkID, result string, detail map[string]any) {
	_ = s.store.InsertAudit(r.Context(), store.Audit{
		ActorType: "admin", ActorID: admin.ID, Action: action,
		TargetType: targetType, TargetID: targetID, NetworkID: nullable(networkID),
		Result: result, DetailJSON: encodeDetail(detail), RequestID: requestID(r),
	})
}

func nullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func encodeDetail(detail map[string]any) string {
	if detail == nil {
		return "{}"
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return "{}"
	}
	return string(raw)
}
