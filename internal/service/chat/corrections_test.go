package chat

import (
	"reflect"
	"strings"
	"testing"

	"yt-marker/internal/domain"
)

func TestCorrectionFields(t *testing.T) {
	before := domain.Marker{Type: "rule", Text: "Jon and Jonas", Tags: []string{"Jon"}, At: 30, Title: "Jonas asks Jon to mark time", Summary: "Jon and John", Reason: "Jon asks", Excerpt: &domain.Excerpt{Start: 29, End: 33}}
	turn, err := correctionDraft([]domain.Marker{before}, []domain.Replacement{{From: "Jon", To: "John"}, {From: "John", To: "Jack"}, {From: "Jonas", To: "James"}})
	must(t, err)
	if !turn.Batch || len(turn.Changes) != 1 {
		t.Fatal(turn)
	}
	want := before
	want.Title = "James asks John to mark time"
	want.Summary = "John and Jack"
	want.Reason = "John asks"
	if !reflect.DeepEqual(*turn.Changes[0].After, want) || !reflect.DeepEqual(*turn.Changes[0].Before, before) {
		t.Fatal(turn)
	}
	for _, bad := range [][]domain.Replacement{nil, {{From: "", To: "John"}}, {{From: "Jon", To: "Jon"}}, {{From: "Jon", To: "John"}, {From: "Jon", To: "Jack"}}, {{From: "Absent", To: "Jon"}}} {
		if _, e := correctionDraft([]domain.Marker{before}, bad); e == nil {
			t.Error(bad)
		}
	}
}

func TestChatEditKeepsWholeSummary(t *testing.T) {
	summary := strings.Repeat("Intro", 60) + "Original ending"
	_, _, rows, err := chatContext([]domain.Cue{{Text: "Intro"}}, []domain.Marker{{Title: "Intro", Summary: summary}}, domain.ChatRequest{Question: "Correct names", Target: 1})
	must(t, err)
	if len(rows) != 1 || rows[0]["summary"] != summary {
		t.Fatal(rows)
	}
}
