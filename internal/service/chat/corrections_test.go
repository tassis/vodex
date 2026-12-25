package chat

import (
	"reflect"
	"strings"
	"testing"

	"yt-marker/internal/domain"
)

func TestCorrectionFields(t *testing.T) {
	before := domain.Marker{Type: "rule", Text: "小名和小名哥", Tags: []string{"小名"}, At: 30, Title: "小名哥請小名記時間", Summary: "小名和小明", Reason: "小名提出要求", Excerpt: &domain.Excerpt{Start: 29, End: 33}}
	turn, err := correctionDraft([]domain.Marker{before}, []domain.Replacement{{From: "小名", To: "小明"}, {From: "小明", To: "阿明"}, {From: "小名哥", To: "大明"}})
	must(t, err)
	if !turn.Batch || len(turn.Changes) != 1 {
		t.Fatal(turn)
	}
	want := before
	want.Title = "大明請小明記時間"
	want.Summary = "小明和阿明"
	want.Reason = "小明提出要求"
	if !reflect.DeepEqual(*turn.Changes[0].After, want) || !reflect.DeepEqual(*turn.Changes[0].Before, before) {
		t.Fatal(turn)
	}
	for _, bad := range [][]domain.Replacement{nil, {{From: "", To: "小明"}}, {{From: "小名", To: "小名"}}, {{From: "小名", To: "小明"}, {From: "小名", To: "阿明"}}, {{From: "沒有出現", To: "小名"}}} {
		if _, e := correctionDraft([]domain.Marker{before}, bad); e == nil {
			t.Error(bad)
		}
	}
}

func TestChatEditKeepsWholeSummary(t *testing.T) {
	summary := strings.Repeat("開場", 60) + "原文結尾"
	_, _, rows, err := chatContext([]domain.Cue{{Text: "開場"}}, []domain.Marker{{Title: "開場", Summary: summary}}, domain.ChatRequest{Question: "更正名字", Target: 1})
	must(t, err)
	if len(rows) != 1 || rows[0]["summary"] != summary {
		t.Fatal(rows)
	}
}
