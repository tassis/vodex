package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"yt-marker/assets/locale"
	"yt-marker/internal/auth"
	"yt-marker/internal/config"
	"yt-marker/internal/service/setup"
	"yt-marker/web"
)

// Setup deliberately mounts no workbench endpoints or OpenAPI routes.
func Setup(cfg config.Settings, credentials *auth.Authenticator, needs setup.Needs, finish func(setup.Input) error) http.Handler {
	m := chi.NewRouter()
	files := web.Handler()
	m.Get("/", http.RedirectHandler("/setup", http.StatusFound).ServeHTTP)
	m.Get("/setup", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/"
		files.ServeHTTP(w, r)
	})
	m.Get("/assets/*", files.ServeHTTP)
	m.Get("/api/setup", respond(func(*http.Request) (any, error) { return needs, nil }))
	m.Post("/api/setup", respond(func(r *http.Request) (any, error) {
		var in setup.Input
		if json.NewDecoder(http.MaxBytesReader(nil, r.Body, 16<<10)).Decode(&in) != nil {
			return nil, errors.New(locale.API.InvalidSetupData)
		}
		return true, finish(in)
	}))
	return (&handler{cfg: cfg, auth: credentials}).protect(m)
}
