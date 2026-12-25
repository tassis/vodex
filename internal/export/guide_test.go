package export

import (
	"testing"

	"yt-marker/internal/domain"
)

func TestGuideSections(t *testing.T) {
	view := domain.Timeline{
		Sections: map[string]*domain.SectionState{"chapter": {State: "done"}, "commands": {State: "done"}, "highlight": {State: "running"}},
		Markers: []domain.Marker{
			{Type: "highlight", Title: "Incomplete"},
			{Type: "rule", At: 20472.6, Title: "Recording", Text: "Keep the quote", Tags: []string{"A", "B"}, Excerpt: &domain.Excerpt{Start: 20464.4, End: 20484}},
			{Type: "both", At: 20, Text: "Time"},
			{Type: "chapter", At: 3, Title: "Opening", Excerpt: &domain.Excerpt{Start: 0, End: 20}},
			{Type: "chapter", At: 5, Pending: true},
		},
	}
	const vid = "g--HoK4FG8I"
	groups := guideSections(view, vid, false, "", "", "")
	if len(groups) != 2 || groups[0].Key != "chapter" || len(groups[0].Entries) != 1 || groups[0].Entries[0].Start != "00:00:00" || len(groups[1].Entries) != 2 || groups[1].Entries[0].Second != 20 {
		t.Fatal(groups)
	}
	scoped := guideSections(view, vid, true, "commands", "B", "all")
	if len(scoped) != 1 || len(scoped[0].Entries) != 1 {
		t.Fatal(scoped)
	}
	event := scoped[0].Entries[0]
	if event.Play != "https://youtu.be/g--HoK4FG8I?t=20464" || event.Jump != "https://youtu.be/g--HoK4FG8I?t=20472" || event.Focus != "05:41:12" || event.Quote != "Keep the quote" {
		t.Fatal(event)
	}
	clip := guideSections(view, "", true, "commands", "", "clip")
	if len(clip) != 1 || len(clip[0].Entries) != 1 || clip[0].Entries[0].Play != "" || clip[0].Entries[0].Jump != "" {
		t.Fatal(clip)
	}
	if len(guideSections(view, vid, false, "highlight", "", "")) != 0 {
		t.Fatal("partial results leaked")
	}
}
