// Generate a standalone guide for the browser regression test.
package main

import (
	"os"
	"vodex/internal/domain"
	"vodex/internal/export"
)

func main() {
	record := domain.Guide{
		ID: 42, Version: 3, Title: "Weekend stream & highlights", Vid: "abcdefghijk",
		View: domain.Timeline{Duration: 7400, Markers: []domain.Marker{
			{Type: "chapter", Title: "Opening", Summary: "Catch up & chat", At: 0},
			{Type: "chapter", Title: "Second match", Summary: "Final round", At: 3723},
			{Type: "highlight", Title: "Last second win", Summary: "The last point", At: 3725, Excerpt: &domain.Excerpt{Start: 3723, End: 3730}},
			{Type: "clip", Title: "Save this replay", Summary: "A close match", Text: "Please clip that!", Reason: "Host request", At: 3740, Excerpt: &domain.Excerpt{Start: 3723, End: 3742}},
		}},
	}
	doc, err := export.RenderGuide(record, "", "", "")
	if err != nil {
		panic(err)
	}
	if _, err = os.Stdout.Write(doc.Body); err != nil {
		panic(err)
	}
}
