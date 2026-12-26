package sound

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"sort"

	"vodex/assets/locale"
	"vodex/internal/domain"
)

const Model = "yamnet-v1-int8-1"

// The output order matches pack.py. Scores are independent sigmoids, not
// mutually exclusive probabilities. Keep the dominant reaction per window.
func classify(scores [classes]float32) (string, float32) {
	kind := ""
	var best float32
	for _, g := range []struct {
		kind     string
		from, to int
		min      float32
	}{
		{"laughter", 0, 6, 0.12}, {"scream", 6, 7, 0.25}, {"cry", 7, 9, 0.30},
		{"applause", 9, 11, 0.30}, {"gasp", 11, 13, 0.25}, {"shout", 13, 15, 0.50},
	} {
		for _, score := range scores[g.from:g.to] {
			if score >= g.min && score > best {
				kind, best = g.kind, score
			}
		}
	}
	// Infant vocalizations often activate both cry and laughter classes.
	if kind == "laughter" && scores[1] > 0.45 {
		if scores[7] >= 0.3 {
			return "cry", scores[7]
		}
		return "", 0
	}
	return kind, best
}

func Detect(ctx context.Context, pcm []byte) ([]domain.AudioEvent, error) {
	n := len(pcm) / 2
	events := []domain.AudioEvent{}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(bytes.Trim(pcm, "\x00")) == 0 {
		return events, nil
	}
	d := newDetector()
	var current domain.AudioEvent
	hits := 0
	flush := func() {
		// Require corroboration from adjacent windows for weaker signals.
		if hits >= 2 || current.Score >= 0.5 {
			current.Score = float32(math.Round(float64(current.Score)*1000) / 1000)
			events = append(events, current)
		}
		hits = 0
	}
	for start := 0; start < n; start += stride {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		d.features(pcm[2*start:], start > 0)
		kind, score := classify(d.scores())
		if kind != "" {
			at := float64(start) / sampleRate
			if current.Kind != kind || at > current.End {
				flush()
				current = domain.AudioEvent{Kind: kind, Start: at}
			}
			hits++
			current.End = float64(min(n, start+patch)) / sampleRate
			current.Score = max(current.Score, score)
		}
		if start+patch >= n {
			break
		}
	}
	flush()
	return events, nil
}

// Offset converts a chunk to the recording clock, including live reconnect gaps.
func Offset(events []domain.AudioEvent, offset float64) {
	for i := range events {
		events[i].Start += offset
		events[i].End += offset
	}
}

// Join contiguous fragments at a chunk boundary without bridging a live gap.
func Append(all, part []domain.AudioEvent) []domain.AudioEvent {
	if len(all) > 0 && len(part) > 0 {
		last := &all[len(all)-1]
		if last.Kind == part[0].Kind && part[0].Start-last.End <= 0.48 {
			last.End = max(last.End, part[0].End)
			last.Score = max(last.Score, part[0].Score)
			part = part[1:]
		}
	}
	return append(all, part...)
}

// Only the analysis copy receives sound hints. The raw transcript and VTT
// remain verbatim, and suspect speech is filtered before this step.
func Annotate(cues []domain.Cue, events []domain.AudioEvent) []domain.Cue {
	if len(events) == 0 {
		return cues
	}
	labels := map[string]string{
		"laughter": locale.Media.Laughter, "scream": locale.Media.Scream,
		"cry": locale.Media.Cry, "applause": locale.Media.Applause, "gasp": locale.Media.Gasp, "shout": locale.Media.Shout,
	}
	out := make([]domain.Cue, len(cues), len(cues)+len(events))
	copy(out, cues)
	for _, e := range events {
		if label := labels[e.Kind]; label != "" {
			text := fmt.Sprintf(locale.Media.SoundHint, label, e.End-e.Start)
			out = append(out, domain.Cue{Start: e.Start, End: e.End, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}
