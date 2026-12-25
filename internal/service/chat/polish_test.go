package chat

import (
	"reflect"
	"strings"
	"testing"

	"yt-marker/internal/domain"
)

func TestPolishBoundaries(t *testing.T) {
	c := []domain.Cue{{Start: 1, Text: "Previous"}, {Start: 10, Text: "Who missed the sign-off?"}, {Start: 20, Text: "Raise your hand"}, {Start: 30, Text: "Next chapter"}}
	events := []domain.Marker{
		{Type: "chapter", At: 1, Title: "Other chapter", Excerpt: &domain.Excerpt{Start: 0, End: 10}},
		{Type: "chapter", At: 10, Title: "Saying goodbye", Summary: "Previous topic", Text: c[1].Text, Excerpt: &domain.Excerpt{Start: 10, End: 30}, Tags: []string{"test"}, Reason: "Original reason"},
	}
	q := domain.ChatRequest{Polish: true, Target: 2}
	msg, allowed, err := polishInput(c, events, q.Target)
	must(t, err)
	if strings.Contains(string(msg), "Other chapter") || strings.Contains(string(msg), "Next chapter") || len(allowed) != 2 || !allowed[2] || !allowed[3] {
		t.Fatal(string(msg))
	}
	for _, bad := range []string{
		`{"title":"Title","summary":"Summary","cite":[4]}`,
		`{"title":"Title","summary":"Summary","cite":[]}`,
		`{"title":"","summary":"Summary","cite":[2]}`,
	} {
		if _, err = polishDraft(bad, q, allowed, c, events); err == nil {
			t.Fatal("invalid proposal accepted", bad)
		}
	}
	raw := `{"title":"Who missed the sign-off?","summary":"Raise your hand if you missed it.","cite":[2,3],"at":0,"reason":"Rewritten","changes":[{"op":"remove","index":1}]}`
	turn, err := polishDraft(raw, q, allowed, c, events)
	must(t, err)
	if len(turn.Changes) != 1 || turn.Changes[0].Index != 2 || len(turn.Evidence) != 2 || turn.Evidence[1].At != 20 {
		t.Fatal(turn)
	}
	want := events[1]
	want.Title, want.Summary = "Who missed the sign-off?", "Raise your hand if you missed it."
	if !reflect.DeepEqual(*turn.Changes[0].After, want) || events[1].Summary != "Previous topic" {
		t.Fatal(turn)
	}
	if _, _, err = polishInput(c, events, 0); err == nil {
		t.Fatal("missing target")
	}
}

func TestPolishLongChapter(t *testing.T) {
	c := make([]domain.Cue, 800)
	for i := range c {
		c[i] = domain.Cue{Start: float64(i), Text: "Full chapter"}
	}
	_, ids, err := polishInput(c, []domain.Marker{{Type: "chapter", Excerpt: &domain.Excerpt{Start: 0, End: 800}}}, 1)
	must(t, err)
	if len(ids) > 360 || !ids[1] || !ids[len(c)] {
		t.Fatal(len(ids))
	}
}
