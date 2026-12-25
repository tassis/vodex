package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/prompt"
	"yt-marker/internal/provider"
)

// A model can cite local line numbers only. Source timestamps never come from
// generated text. The command time stays independent of the proposed excerpt.
type contextLine struct {
	ID     int    `json:"id"`
	Offset int    `json:"seconds"`
	Text   string `json:"text"`
	Target bool   `json:"target,omitempty"`
}

type window struct {
	Lines  []contextLine
	Cues   []domain.Cue
	Target int
}

type decision struct {
	Category string `json:"category,omitempty"`
	Type     string `json:"type"`
	Summary  string `json:"summary"`
	From     int    `json:"from"`
	To       int    `json:"to"`
}

func contextWindow(cues []domain.Cue, h Match, before, after int) window {
	lo, hi := h.index, h.index+1
	start, end := h.At-float64(before*60), h.At+float64(after*60)
	for lo > 0 && cues[lo-1].End >= start {
		lo--
	}
	for hi < len(cues) && cues[hi].Start <= end {
		hi++
	}
	w := window{Cues: cues[lo:hi], Target: h.index - lo + 1}
	for i, c := range w.Cues {
		w.Lines = append(w.Lines, contextLine{ID: i + 1, Offset: int(math.Round(c.Start - h.At)), Text: c.Text, Target: i+1 == w.Target})
	}
	return w
}

func parseDecision(raw string) decision {
	d, ok := decodeDecision(raw)
	if !ok {
		return decision{Type: "review"}
	}
	return d
}

func decodeDecision(raw string) (decision, bool) {
	_, tail, found := strings.Cut(raw, "</think>")
	if found {
		raw = tail
	}
	a, b := strings.IndexByte(raw, '{'), strings.LastIndexByte(raw, '}')
	var d decision
	if a < 0 || b <= a || json.Unmarshal([]byte(raw[a:b+1]), &d) != nil {
		return decision{}, false
	}
	switch d.Type {
	case "clip", "mark", "both", "review", "skip":
		return d, true
	default:
		return decision{}, false
	}
}

func (w window) apply(m *domain.Marker, d decision) {
	m.Type = d.Type
	m.Category = d.Category
	if d.Type == "skip" {
		return
	}
	m.Summary = strings.TrimSpace(d.Summary)
	if d.Type == "review" || m.Summary == "" || d.From < 1 || d.To < d.From || d.To > len(w.Cues) || d.From > w.Target {
		m.Type = "review"
		return
	}
	a, b := w.Cues[d.From-1], w.Cues[d.To-1]
	if a.Start < 0 || a.Start > m.At || b.End <= a.Start {
		m.Type = "review"
		return
	}
	m.Excerpt = &domain.Excerpt{Start: a.Start, End: b.End}
}

func classify(ctx context.Context, c provider.Chat, model string, lines []contextLine, text string) (decision, error) {
	msg, _ := json.Marshal(map[string]any{"context": lines, "match": text})
	raw, err := c.Chat(ctx, model, prompt.Decision, msg, 512)
	if err != nil {
		return decision{}, err
	}
	d, ok := decodeDecision(raw)
	if !ok {
		return decision{}, provider.Retryable(errors.New(locale.Analysis.InvalidDecision))
	}
	return d, nil
}
