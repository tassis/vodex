package api

import (
	"errors"
	"fmt"
	"net/http"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/export"
)

func (s *handler) guide(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		http.Error(w, locale.API.AnalysisNotFound, 404)
		return
	}
	record, err := s.Guide(r.Context(), id)
	if errors.Is(err, domain.ErrGuideNotFound) {
		http.Error(w, err.Error(), 404)
		return
	}
	if err != nil {
		http.Error(w, locale.API.ReadAnalysis, 500)
		return
	}
	q := r.URL.Query()
	doc, err := export.RenderGuide(record, q.Get("section"), q.Get("tag"), q.Get("filter"))
	if errors.Is(err, export.ErrEmptyGuide) {
		http.Error(w, err.Error(), 404)
		return
	}
	if err != nil {
		http.Error(w, locale.API.BuildHTML, 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", doc.Policy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if q.Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", doc.Filename))
	}
	w.Write(doc.Body)
}
func (s *handler) captions(w http.ResponseWriter, r *http.Request) {
	a, err := pathID(r, "id")
	if err != nil {
		http.Error(w, locale.API.TranscriptNotFound, 404)
		return
	}
	cues, err := s.Transcript(r.Context(), a)
	if err != nil {
		http.Error(w, locale.API.TranscriptNotFound, 404)
		return
	}
	w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=yt-marker-%d.vtt", a))
	export.WriteVTT(w, cues)
}
