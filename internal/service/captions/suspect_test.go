package captions

import (
	"testing"

	"yt-marker/internal/domain"
)

func TestSuspectTimings(t *testing.T) {
	const phrase = "Repeated words during the music"
	row := func(at float64, collapse bool) domain.Cue {
		q := domain.Cue{Start: at, End: at + 1, Text: phrase}
		for i := range 8 {
			w := domain.Word{Start: at + float64(i)/8}
			if i > 0 && collapse {
				w.Start = q.End
			}
			q.Words = append(q.Words, w)
		}
		return q
	}
	c := []domain.Cue{row(28, true), row(58, false), row(88, false), {Start: 89, Text: phrase}, row(92, false), row(93, false), row(94, false)}
	good := AnalysisCues(c)
	glitch := row(20, true)
	glitch.Start = glitch.End - 0.2
	if SuspectLines([]domain.Cue{glitch})[0] {
		t.Fatal("a single short alignment error is not enough")
	}
	if len(good) != 4 || good[0].Start != 89 || c[0].Start != 28 || c[0].Text != phrase {
		t.Fatal(good)
	}
}
