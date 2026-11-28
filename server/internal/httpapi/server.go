package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/binhy/binerp/server/internal/auth"
	"github.com/binhy/binerp/server/internal/config"
	"github.com/binhy/binerp/server/internal/easytier"
	"github.com/binhy/binerp/server/internal/network"
	"github.com/binhy/binerp/server/internal/profile"
	"github.com/binhy/binerp/server/internal/store"
)

type Deps struct {
	OIDC          *auth.OIDCService
	Signer        *profile.Signer
	EasytierAdmin easytier.Admin
}

type contextKey string

const requestIDKey contextKey = "request_id"

type Server struct {
	cfg            *config.Config
	store          *store.Store
	networks       *network.Service
	oidc           *auth.OIDCService
	signer         *profile.Signer
	easytierAdmin  easytier.Admin
	mux            *http.ServeMux
	limiter        *rateLimiter
	dummyAdminHash string
	profileLocks   sync.Map
}

func New(cfg *config.Config, db *store.Store) *Server {
	return NewWithDeps(cfg, db, Deps{})
}

func NewWithDeps(cfg *config.Config, db *store.Store, deps Deps) *Server {
	dummyHash, _ := auth.HashPassword("binerp-invalid-admin-password")
	s := &Server{
		cfg:            cfg,
		store:          db,
		networks:       &network.Service{Store: db},
		oidc:           deps.OIDC,
		signer:         deps.Signer,
		easytierAdmin:  deps.EasytierAdmin,
		mux:            http.NewServeMux(),
		limiter:        newRateLimiter(10, time.Minute),
		dummyAdminHash: dummyHash,
	}
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.recoverer(s.requestID(s.logging(s.mux)))
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /healthz", s.health)
	s.mux.HandleFunc("GET /api/client/config", s.clientConfig)
	s.mux.HandleFunc("GET /api/auth/start", s.macAuthStart)
	s.mux.HandleFunc("POST /api/auth/callback", s.macAuthCallback)
	s.mux.HandleFunc("POST /api/logout", s.macLogout)
	s.mux.HandleFunc("POST /api/devices/register", s.macRegisterDevice)
	s.mux.HandleFunc("GET /api/profile", s.macProfile)
	s.mux.HandleFunc("GET /api/profile/public-key", s.macProfilePublicKey)
	s.mux.HandleFunc("GET /api/device/status", s.macDeviceStatus)
	s.mux.HandleFunc("POST /admin/api/login", s.adminLogin)
	s.mux.HandleFunc("POST /admin/api/logout", s.adminLogout)
	s.mux.HandleFunc("GET /admin/api/me", s.adminMe)
	s.mux.HandleFunc("POST /admin/api/password", s.adminChangePassword)
	s.mux.HandleFunc("GET /admin/api/oidc/start", s.adminOIDCStart)
	s.mux.HandleFunc("GET /admin/api/oidc/callback", s.adminOIDCCallback)
	s.mux.HandleFunc("POST /admin/api/oidc/unbind", s.adminOIDCUnbind)
	s.mux.HandleFunc("GET /admin/api/networks", s.adminListNetworks)
	s.mux.HandleFunc("POST /admin/api/networks", s.adminCreateNetwork)
	s.mux.HandleFunc("GET /admin/api/networks/{id}", s.adminGetNetwork)
	s.mux.HandleFunc("PATCH /admin/api/networks/{id}", s.adminUpdateNetwork)
	s.mux.HandleFunc("DELETE /admin/api/networks/{id}", s.adminDeleteNetwork)
	s.mux.HandleFunc("GET /admin/api/devices", s.adminListDevices)
	s.mux.HandleFunc("PATCH /admin/api/devices/{id}", s.adminUpdateDevice)
	s.mux.HandleFunc("POST /admin/api/devices/{id}/rotate", s.adminRotateDevice)
	s.mux.HandleFunc("POST /admin/api/devices/{id}/revoke", s.adminRevokeDevice)
	s.mux.HandleFunc("POST /admin/api/devices/{id}/toggle", s.adminToggleDevice)
	s.mux.HandleFunc("GET /admin/api/users", s.adminListUsers)
	s.mux.HandleFunc("POST /admin/api/users/{id}/toggle", s.adminToggleUser)
	s.mux.HandleFunc("GET /admin/api/audits", s.adminListAudits)
	s.mux.HandleFunc("GET /admin/api/overview", s.adminOverview)
	s.mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusFound)
	})
	s.mux.HandleFunc("GET /admin/", s.adminStatic)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DB.PingContext(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "db_unavailable", "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.NewString()
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("http method=%s path=%s status=%d duration=%s request_id=%s",
			r.Method, r.URL.Path, rec.status, time.Since(start), requestID(r))
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic path=%s request_id=%s error=%v", r.URL.Path, requestID(r), recovered)
				writeError(w, http.StatusInternalServerError, "internal_error", "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func requestID(r *http.Request) string {
	if value, ok := r.Context().Value(requestIDKey).(string); ok {
		return value
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func decodeJSON(r *http.Request, target any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

func sameToken(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func safeEqualFold(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func (s *Server) deviceProfileLock(deviceID string) *sync.Mutex {
	lock, _ := s.profileLocks.LoadOrStore(deviceID, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	entries map[string]rateEntry
}

type rateEntry struct {
	count   int
	resetAt time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, entries: map[string]rateEntry{}}
}

func (l *rateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	nowTime := time.Now()
	entry := l.entries[key]
	if entry.resetAt.Before(nowTime) {
		entry = rateEntry{resetAt: nowTime.Add(l.window)}
	}
	if entry.count >= l.limit {
		l.entries[key] = entry
		return false
	}
	entry.count++
	l.entries[key] = entry
	return true
}
