package httpapi

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/binhy/binerp/server/webdist"
)

const adminPlaceholder = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>BinERP</title></head>
<body><h1>BinERP</h1><p>管理端尚未构建。运行 <code>cd web && npm install && npm run build</code> 后重新编译服务。</p></body></html>`

func (s *Server) adminStatic(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/admin/api" || strings.HasPrefix(r.URL.Path, "/admin/api/") {
		writeError(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	assets, err := fs.Sub(webdist.Assets, "dist")
	if err != nil {
		writeAdminPlaceholder(w)
		return
	}
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		writeAdminPlaceholder(w)
		return
	}
	requestPath := strings.TrimPrefix(r.URL.Path, "/admin")
	requestPath = strings.TrimPrefix(requestPath, "/")
	if requestPath == "" {
		requestPath = "index.html"
	}
	cleaned := strings.TrimPrefix(path.Clean("/"+requestPath), "/")
	if info, err := fs.Stat(assets, cleaned); err != nil || info.IsDir() {
		if path.Ext(cleaned) != "" {
			writeError(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		cleaned = "index.html"
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'")
	if strings.HasPrefix(cleaned, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	data, err := fs.ReadFile(assets, cleaned)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	http.ServeContent(w, r, cleaned, time.Time{}, bytes.NewReader(data))
}

func writeAdminPlaceholder(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(adminPlaceholder))
}
