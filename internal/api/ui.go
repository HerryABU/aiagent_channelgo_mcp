package api

import (
	"embed"
	"net/http"
)

//go:embed web/index.html web/login.html web/app.js web/style.css
var webAssets embed.FS

func (s *Server) ui(w http.ResponseWriter, r *http.Request) {
	path := "web/index.html"
	switch r.URL.Path {
	case "/app.js":
		path = "web/app.js"
	case "/style.css":
		path = "web/style.css"
	case "/login":
		path = "web/login.html"
	case "/logs", "/", "/index.html":
	default:
		http.NotFound(w, r)
		return
	}
	b, err := webAssets.ReadFile(path)
	if err != nil {
		http.Error(w, "界面资源缺失", http.StatusInternalServerError)
		return
	}
	switch path {
	case "web/app.js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case "web/style.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	_, _ = w.Write(b)
}
