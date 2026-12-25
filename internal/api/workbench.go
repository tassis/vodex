package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
)

func (h *handler) segment(r *http.Request) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	i, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil || i < 0 {
		return nil, errors.New(locale.API.InvalidSegment)
	}
	return h.Segment(r.Context(), id, i)
}

func (h *handler) change(r *http.Request) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	action := chi.URLParam(r, "action")
	var input struct{ URL string }
	if action == "resume-live" {
		if err = json.NewDecoder(r.Body).Decode(&input); err != nil {
			return nil, err
		}
	}
	return h.ChangeJob(r.Context(), id, action, input.URL)
}

func (h *handler) audio(r *http.Request) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	switch chi.URLParam(r, "action") {
	case "delete":
		return h.DeleteAudio(r.Context(), id)
	case "pin":
		var b struct{ Pinned bool }
		if json.NewDecoder(r.Body).Decode(&b) != nil {
			return nil, errors.New(locale.API.SelectRetention)
		}
		return h.PinAudio(r.Context(), id, b.Pinned)
	case "transcribe":
		var b struct{ ASR, Request string }
		if json.NewDecoder(r.Body).Decode(&b) == nil {
			return h.TranscribeAudio(r.Context(), id, b.ASR, b.Request)
		}
	}
	return nil, errors.New(locale.API.SelectModel)
}

func (h *handler) judge(r *http.Request) (any, error) {
	id, err := pathID(r, "version")
	if err != nil {
		return nil, err
	}
	var b struct{ Models domain.Selection }
	if err = json.NewDecoder(r.Body).Decode(&b); err != nil {
		return nil, err
	}
	return h.JudgeVersion(r.Context(), id, b.Models)
}

func (h *handler) ask(r *http.Request) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var q domain.ChatRequest
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		return nil, errors.New(locale.API.InvalidChat)
	}
	return h.AskChat(r.Context(), id, q)
}

func (h *handler) resolve(r *http.Request) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	turn, err := pathID(r, "turn")
	if err != nil {
		return nil, err
	}
	var b struct{ Action string }
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		return nil, errors.New(locale.API.InvalidAction)
	}
	return h.ResolveChat(r.Context(), id, turn, b.Action)
}

func (h *handler) correct(r *http.Request) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var b struct{ Replacements []domain.Replacement }
	if json.NewDecoder(r.Body).Decode(&b) != nil {
		return nil, errors.New(locale.API.ProvideCorrections)
	}
	return h.CorrectText(r.Context(), id, b.Replacements)
}
