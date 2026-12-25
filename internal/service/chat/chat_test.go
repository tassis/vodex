package chat

import (
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/prompt"
	"yt-marker/internal/testutil"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func TestChatScope(t *testing.T) {
	c := []domain.Cue{{Start: 1, End: 3, Text: "Passing over to the audience"}, {Start: 4, End: 7, Text: "I am the substitute"}, {Start: 8, End: 10, Text: "Host is back"}}
	lo, hi := 4., 7.
	q := domain.ChatRequest{Question: "Substitute", Start: &lo, End: &hi}
	allowed, lines, _, e := chatContext(c, nil, q)
	must(t, e)
	if len(lines) != 1 || !allowed[2] {
		t.Fatal("range ignored")
	}
	for _, raw := range []string{`{"answer":"x","cite":[3]}`, `{"answer":"x","changes":[{"op":"remove","index":1}]}`, `{"answer":"x","changes":[{"op":"add","type":"highlight","title":"x","summary":"x","from":2,"focus":2,"to":3}]}`} {
		var reply chatResponse
		must(t, prompt.DecodeObject(raw, &reply))
		if _, e = reply.validate(q, allowed, c, nil); e == nil {
			t.Fatal("allowed invalid edits")
		}
	}
}

func TestChatRanksOppositeScript(t *testing.T) {
	var sample struct {
		Text    string
		Queries []string
	}
	testutil.LoadJSON(t, "ranking.json", &sample)

	c := make([]domain.Cue, 501)
	for i := range c {
		c[i] = domain.Cue{Start: float64(i), End: float64(i + 1), Text: "Skip"}
	}
	c[499].Text = sample.Text
	for _, query := range sample.Queries {
		allowed, _, _, err := chatContext(c, nil, domain.ChatRequest{Question: query})
		must(t, err)
		if !allowed[500] || len(allowed) > 360 || c[499].Text != sample.Text {
			t.Fatal("missing original citation for", query)
		}
	}
}
