package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"vodex/assets/locale"
	"vodex/internal/auth"
	"vodex/internal/config"
	"vodex/internal/domain"
	"vodex/web"
)

type handler struct {
	Service
	tasks *chi.Mux
	cfg   config.Settings
	auth  *auth.Authenticator
}

func New(s Service, cfg config.Settings, credentials *auth.Authenticator) http.Handler {
	h := &handler{Service: s, cfg: cfg, auth: credentials}
	m := chi.NewRouter()
	m.Use(middleware.GetHead)
	m.Get("/setup", http.RedirectHandler("/", http.StatusFound).ServeHTTP)
	m.Get("/api/config", respond(func(*http.Request) (any, error) { return cfg.Public(), nil }))
	m.Get("/api/models", read(s.Models))
	m.Post("/api/tools/check", read(s.CheckTools))
	m.Post("/api/tools/yt-dlp/update", read(s.UpdateDownloader))

	m.Get("/api/jobs", read(s.Jobs))
	m.Post("/api/jobs", body(s.Enqueue))
	m.Get("/api/jobs/{id}", byID("id", s.Results))
	m.Get("/api/jobs/{id}/timeline", byID("id", s.Timeline))
	m.Get("/api/jobs/{id}/segments/{index}", respond(h.segment))
	m.Get("/api/jobs/{id}/guide.html", h.guide)
	m.Post("/api/jobs/{id}/rejudge", rejudge("id", s.RejudgeJob))
	m.Post("/api/jobs/{id}/{action}", respond(h.change))
	m.Get("/api/jobs/{id}/chat", byID("id", s.ChatHistory))
	m.Post("/api/jobs/{id}/chat", respond(h.ask))
	m.Post("/api/jobs/{id}/chat/{turn}", respond(h.resolve))
	m.Post("/api/jobs/{id}/corrections", respond(h.correct))

	m.Get("/api/videos", read(s.Videos))
	m.Get("/api/audio", read(s.AudioLibrary))
	m.Post("/api/audio/{id}/{action}", respond(h.audio))
	m.Get("/api/transcripts", read(s.Transcripts))
	m.Get("/api/transcripts/{id}/audio-events", byID("id", s.AudioEvents))
	m.Get("/api/transcripts/{id}/lines", byID("id", s.TranscriptLines))
	m.Get("/api/transcripts/{id}/captions.vtt", h.captions)
	m.Post("/api/transcripts/{asset}/judge", rejudge("asset", s.RejudgeAsset))
	m.Post("/api/transcripts/{id}/delete", byID("id", s.DeleteTranscript))
	m.Post("/api/versions/{version}/judge", respond(h.judge))
	m.Post("/api/versions/{version}/delete", byID("version", s.DeleteVersion))

	m.Get("/api/profiles", read(s.Profiles))
	m.Post("/api/profiles", body(s.SaveProfile))
	m.Post("/api/profiles/{id}/default", byID("id", s.ChooseProfile))
	m.Post("/api/profiles/{id}/delete", byID("id", s.DeleteProfile))
	h.tasks = chi.NewRouter()
	h.tasks.Use(middleware.GetHead)
	registerTasks(h.tasks, s, credentials != nil)
	m.Get("/*", web.Handler().ServeHTTP)
	return h.protect(m)
}

// The Svelte client expects a bare JSON value or a {"detail": ...} error.
func respond(fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
		v, err := fn(r)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			v = map[string]string{"detail": err.Error()}
		}
		if err := json.NewEncoder(w).Encode(v); err != nil {
			log.Print(err)
		}
	}
}

func pathID(r *http.Request, key string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, key), 10, 64)
	if err != nil || id < 1 {
		return 0, errors.New(locale.API.InvalidID)
	}
	return id, nil
}

func read[T any](fn func(context.Context) (T, error)) http.HandlerFunc {
	return respond(func(r *http.Request) (any, error) { return fn(r.Context()) })
}

func byID[T any](key string, fn func(context.Context, int64) (T, error)) http.HandlerFunc {
	return respond(func(r *http.Request) (any, error) {
		id, err := pathID(r, key)
		if err != nil {
			return nil, err
		}
		return fn(r.Context(), id)
	})
}

func body[B, T any](fn func(context.Context, B) (T, error)) http.HandlerFunc {
	return respond(func(r *http.Request) (any, error) {
		var input B
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			return nil, err
		}
		return fn(r.Context(), input)
	})
}

func rejudge(key string, fn func(context.Context, int64, *domain.Selection) (int64, error)) http.HandlerFunc {
	return respond(func(r *http.Request) (any, error) {
		id, err := pathID(r, key)
		if err != nil {
			return nil, err
		}
		var input struct{ Models *domain.Selection }
		if r.ContentLength != 0 {
			if err = json.NewDecoder(r.Body).Decode(&input); err != nil {
				return nil, err
			}
		}
		return fn(r.Context(), id, input.Models)
	})
}
