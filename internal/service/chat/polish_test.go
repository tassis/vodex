package chat

import (
	"reflect"
	"strings"
	"testing"

	"yt-marker/internal/domain"
)

func TestPolishBoundaries(t *testing.T) {
	c := []domain.Cue{{Start: 1, Text: "前章"}, {Start: 10, Text: "還有誰沒啾到？"}, {Start: 20, Text: "快舉手"}, {Start: 30, Text: "下章"}}
	events := []domain.Marker{
		{Type: "chapter", At: 1, Title: "其他章", Excerpt: &domain.Excerpt{Start: 0, End: 10}},
		{Type: "chapter", At: 10, Title: "收尾與自由互動", Summary: "承接前章", Text: c[1].Text, Excerpt: &domain.Excerpt{Start: 10, End: 30}, Tags: []string{"測試"}, Reason: "原原因"},
	}
	q := domain.ChatRequest{Polish: true, Target: 2}
	msg, allowed, err := polishInput(c, events, q.Target)
	must(t, err)
	if strings.Contains(string(msg), "其他章") || strings.Contains(string(msg), "下章") || len(allowed) != 2 || !allowed[2] || !allowed[3] {
		t.Fatal(string(msg))
	}
	for _, bad := range []string{
		`{"title":"標題","summary":"摘要","cite":[4]}`,
		`{"title":"標題","summary":"摘要","cite":[]}`,
		`{"title":"","summary":"摘要","cite":[2]}`,
	} {
		if _, err = polishDraft(bad, q, allowed, c, events); err == nil {
			t.Fatal("invalid proposal accepted", bad)
		}
	}
	raw := `{"title":"誰還沒收到晚安啾？","summary":"還沒收到的人快舉手。","cite":[2,3],"at":0,"reason":"改寫","changes":[{"op":"remove","index":1}]}`
	turn, err := polishDraft(raw, q, allowed, c, events)
	must(t, err)
	if len(turn.Changes) != 1 || turn.Changes[0].Index != 2 || len(turn.Evidence) != 2 || turn.Evidence[1].At != 20 {
		t.Fatal(turn)
	}
	want := events[1]
	want.Title, want.Summary = "誰還沒收到晚安啾？", "還沒收到的人快舉手。"
	if !reflect.DeepEqual(*turn.Changes[0].After, want) || events[1].Summary != "承接前章" {
		t.Fatal(turn)
	}
	if _, _, err = polishInput(c, events, 0); err == nil {
		t.Fatal("missing target")
	}
}

func TestPolishLongChapter(t *testing.T) {
	c := make([]domain.Cue, 800)
	for i := range c {
		c[i] = domain.Cue{Start: float64(i), Text: "完整章節"}
	}
	_, ids, err := polishInput(c, []domain.Marker{{Type: "chapter", Excerpt: &domain.Excerpt{Start: 0, End: 800}}}, 1)
	must(t, err)
	if len(ids) > 360 || !ids[1] || !ids[len(c)] {
		t.Fatal(len(ids))
	}
}
