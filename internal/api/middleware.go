package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"vodex/assets/locale"
	"vodex/web"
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
		// Normalize the legacy header before OpenAPI request validation.
		if _, present := r.Header["X-Vodex"]; !present && r.Header.Get("X-YT-Marker") == "1" {
			r.Header.Set("X-Vodex", "1")
		}
		marked := r.Header.Get("X-Vodex") == "1"
		// Dispatch task credentials only to the isolated task router. Never
		// fall back to a browser session after an explicit Bearer failure.
		scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		bearer := strings.EqualFold(scheme, "Bearer")
		if bearer {
			if len(r.Header.Values("Authorization")) != 1 || !s.auth.ValidTaskKey(token) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="vodex"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
		}
		taskRoute := s.tasks != nil && (route == "/api/tasks" || strings.HasPrefix(route, "/api/tasks/") || strings.HasPrefix(route, "/api/openapi."))
		if bearer && !taskRoute {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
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
		if !bearer && !s.auth.Authorized(r) {
			if r.Method == http.MethodGet && (route == "/" || route == "/setup") && strings.Contains(r.Header.Get("Accept"), "text/html") {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			// Let the UI handle session expiry without a native password dialog.
			if !marked || r.Header.Get("Accept") != "application/json" {
				w.Header().Set("WWW-Authenticate", `Basic realm="vodex", charset="UTF-8"`)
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
		if taskRoute {
			s.tasks.ServeHTTP(w, r)
			return
		}
		m.ServeHTTP(w, r)
	})
}
