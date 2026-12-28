package host

import (
	"embed"
	"net/http"
)

//go:embed ui/index.html ui/app.css ui/app.js
var uiFS embed.FS

var uiHTML, _ = uiFS.ReadFile("ui/index.html")
var uiCSS, _ = uiFS.ReadFile("ui/app.css")
var uiJS, _ = uiFS.ReadFile("ui/app.js")

const uiCSP = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func (h *Host) handleUI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", uiCSP)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(uiHTML)
}

func (h *Host) handleCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Content-Security-Policy", uiCSP)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(uiCSS)
}

func (h *Host) handleJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Content-Security-Policy", uiCSP)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(uiJS)
}
