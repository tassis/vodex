package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"yt-marker/assets/locale"
	"yt-marker/web"
)

func (s *handler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var input struct {
		Password string `json:"password"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input) != nil || !s.auth.Login(w, r, input.Password) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"detail": locale.API.IncorrectPassword})
		return
	}
	json.NewEncoder(w).Encode(true)
}

func (s *handler) protect(m http.Handler) http.Handler {
	files := web.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !s.cfg.AcceptHost(r) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		route := r.URL.Path
		marked := r.Header.Get("X-YT-Marker") == "1"
		if s.auth != nil {
			// Serve the login shell and its compiled assets directly, never dispatch
			// an anonymous asset request to the application router.
			if r.Method == http.MethodGet && (route == "/login" || strings.HasPrefix(route, "/assets/")) {
				if route == "/login" {
					r.URL.Path = "/"
				}
				files.ServeHTTP(w, r)
				return
			}
			if route == "/api/login" && r.Method == http.MethodPost && marked {
				s.login(w, r)
				return
			}
		}
		if !s.auth.Authorized(r) {
			if r.Method == http.MethodGet && (route == "/" || route == "/setup") && strings.Contains(r.Header.Get("Accept"), "text/html") {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			// Let the UI handle session expiry without a native password dialog.
			if !marked || r.Header.Get("Accept") != "application/json" {
				w.Header().Set("WWW-Authenticate", `Basic realm="YT Marker", charset="UTF-8"`)
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !marked {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if s.auth != nil && r.Method == http.MethodPost && route == "/api/logout" {
			s.auth.Logout(w, r)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(true)
			return
		}
		m.ServeHTTP(w, r)
	})
}
