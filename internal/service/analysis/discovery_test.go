package analysis

import (
	"strings"
	"testing"

	"yt-marker/internal/domain"
)

func TestDiscoveryCoverage(t *testing.T) {
	var cues []domain.Cue
	for i := 0; i < 850; i++ {
		cues = append(cues, domain.Cue{Start: float64(i) / 2, End: float64(i)/2 + 0.5, Text: strings.Repeat("話", 30)})
	}
	next := 0
	for _, b := range scanBlocks(cues) {
		if b.first != next || b.end <= next || b.end-b.first > 200 || b.lo > b.first || b.hi < b.end {
			t.Fatal(b)
		}
		next = b.end
	}
	if next != len(cues) {
		t.Fatal("incomplete coverage")
	}
	if _, e := decodeFindings(`{"type":"skip"}`); e == nil {
		t.Fatal("wrong response schema accepted")
	}
}
