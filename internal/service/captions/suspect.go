package captions

import (
	"strings"

	"yt-marker/internal/domain"
)

// Whisper sometimes aligns almost an entire sentence to the last instant
// of a decoding window. A repeated phrase on its own isn't sufficient:
// people repeat themselves, and uploaded captions have no word timings.
func SuspectLines(c []domain.Cue) []bool {
	flags := make([]bool, len(c))
	for i, q := range c {
		n := len(q.Words)
		// Short alignment glitches also occur in genuine, rapidly spoken dialogue.
		if n < 8 || q.End-q.Start < 1 {
			continue
		}
		atEnd := 0
		for _, w := range q.Words {
			if w.Start >= q.End-0.04 && w.Start <= q.End {
				atEnd++
			}
		}
		if atEnd*5 >= n*4 {
			flags[i] = true
		}
	}
	// Extend a confirmed timing anomaly through adjacent repetitions, including
	// partial repetitions where the decoder eventually starts producing noise.
	for i := 0; i < len(c); i++ {
		q := c[i]
		if !flags[i] {
			continue
		}
		text := []rune(strings.Join(strings.Fields(q.Text), ""))
		if len(text) < 8 {
			continue
		}
		prefix := string(text[:6])
		stop := i + 1
		for stop < len(c) && len(c[stop].Words) > 0 && c[stop].Start-c[stop-1].End <= 35 &&
			strings.Contains(strings.Join(strings.Fields(c[stop].Text), ""), prefix) {
			stop++
		}
		if stop-i >= 3 {
			for k := i + 1; k < stop; k++ {
				flags[k] = true
			}
			i = stop - 1
		}
	}
	return flags
}

func AnalysisCues(c []domain.Cue) []domain.Cue {
	flags := SuspectLines(c)
	out := make([]domain.Cue, 0, len(c))
	for i, q := range c {
		if !flags[i] {
			out = append(out, q)
		}
	}
	return out
}
