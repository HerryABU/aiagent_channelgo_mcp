package api

import (
	"embed"
	"net/http"
	"path/filepath"
	"strings"
)

//go:embed web/dist
var webDist embed.FS

// ui 提供 Vue CSR 构建产物；登录页与操控台是 Vite 多入口。
func (s *Server) ui(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	switch path {
	case "", "index.html", "logs":
		path = "index.html"
	case "login":
		path = "login.html"
	}
	if path == "" || strings.Contains(path, "..") {
		http.NotFound(w, r)
		return
	}
	b, err := webDist.ReadFile("web/dist/" + filepath.ToSlash(path))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch filepath.Ext(path) {
	case ".js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	_, _ = w.Write(b)
}
