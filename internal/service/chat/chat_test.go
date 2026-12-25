package chat

import (
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/prompt"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func TestChatScope(t *testing.T) {
	c := []domain.Cue{{Start: 1, End: 3, Text: "交給觀眾"}, {Start: 4, End: 7, Text: "由我代班"}, {Start: 8, End: 10, Text: "主播回來了"}}
	lo, hi := 4., 7.
	q := domain.ChatRequest{Question: "代班", Start: &lo, End: &hi}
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
	c := make([]domain.Cue, 501)
	for i := range c {
		c[i] = domain.Cue{Start: float64(i), End: float64(i + 1), Text: "略過"}
	}
	c[499].Text = "观众接手"
	for _, query := range []string{"觀眾", "眾"} {
		allowed, _, _, err := chatContext(c, nil, domain.ChatRequest{Question: query})
		must(t, err)
		if !allowed[500] || len(allowed) > 360 || c[499].Text != "观众接手" {
			t.Fatal("missing original citation for", query)
		}
	}
}
