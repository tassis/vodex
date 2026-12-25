package analysis

import (
	"fmt"
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/store"
)

func TestContextAcrossChunks(t *testing.T) {
	var all []domain.Cue
	for i := 1; i <= 501; i += 5 {
		all = append(all, domain.Cue{Start: float64(i), End: float64(i + 2), Text: fmt.Sprint(i)})
	}
	all[60].Text = "Make this a short"
	hits := Candidates(all, "", true)
	if len(hits) != 1 {
		t.Fatal(hits)
	}
	h := hits[0]
	w := contextWindow(all, h, 3, 2)
	if w.Target != 37 || len(w.Lines) != 61 || w.Lines[0].Offset != -180 || w.Lines[60].Offset != 120 {
		t.Fatalf("bad context %d %v", w.Target, w.Lines)
	}
	for i, l := range w.Lines {
		if l.ID != i+1 || l.Target != (i == 36) || l.Text != all[i+24].Text {
			t.Fatal(i, l)
		}
	}
	narrow := contextWindow(all, h, 1, 1)
	if len(narrow.Lines) != 25 || store.Signature(narrow.Lines) == store.Signature(w.Lines) {
		t.Fatal(narrow.Lines)
	}
	d := parseDecision("<think>ignored {}</think>" + `{"type":"clip","summary":" Last round comeback ","from":13,"to":35}`)
	w.apply(&h.Marker, d)
	if h.At != 301 || h.Type != "clip" || h.Summary != "Last round comeback" || h.Excerpt == nil || *h.Excerpt != (domain.Excerpt{Start: 181, End: 293}) {
		t.Fatal(h)
	}
}

func TestUncertainExcerpt(t *testing.T) {
	w := contextWindow([]domain.Cue{{Start: 0, End: 5}, {Start: 5, End: 7}}, Match{Marker: domain.Marker{At: 0}}, 3, 2)
	for _, s := range []string{
		"invalid", `{"type":"other"}`, `{"type":"mark","summary":"Unsure","from":0,"to":0}`,
		`{"type":"clip","summary":"x","from":2,"to":2}`, `{"type":"clip","summary":"x","from":1,"to":3}`,
		`{"type":"clip","summary":"x","from":1,"to":0}`, `{"type":"review","summary":"x","from":1,"to":2}`,
		`{"type":"clip","from":1,"to":2}`,
	} {
		m := domain.Marker{}
		w.apply(&m, parseDecision(s))
		if m.Type != "review" || m.Excerpt != nil {
			t.Fatal(s, m)
		}
	}
	m := domain.Marker{}
	w.apply(&m, parseDecision(`{"type":"skip","summary":"x","from":1,"to":2}`))
	if m.Type != "skip" || m.Excerpt != nil || m.Summary != "" {
		t.Fatal(m)
	}
}
