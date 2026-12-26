package sound

import (
	"context"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"vodex/assets/locale"
	"vodex/internal/domain"
)

func TestDetector(t *testing.T) {
	pcm := make([]byte, sampleRate*2)
	for i := range sampleRate {
		binary.LittleEndian.PutUint16(pcm[i*2:], uint16(int16(2000*math.Sin(2*math.Pi*440*float64(i)/sampleRate))))
	}
	out, err := Detect(t.Context(), pcm)
	if err != nil || len(out) != 0 {
		t.Fatal("tone classified as reaction", out, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = Detect(ctx, pcm); err != context.Canceled {
		t.Fatal("missed cancellation", err)
	}
	for i, want := range []string{"laughter", "laughter", "laughter", "laughter", "laughter", "laughter", "scream", "cry", "cry", "applause", "applause", "gasp", "gasp", "shout", "shout"} {
		var scores [classes]float32
		scores[i] = 0.8
		if i == 1 {
			want = ""
		}
		if actual, _ := classify(scores); actual != want {
			t.Fatal(i, actual)
		}
	}
}

func TestJoinAndAnnotate(t *testing.T) {
	part := []domain.AudioEvent{{Start: 0, End: 2, Kind: "laughter", Score: .7}}
	Offset(part, 300)
	all := Append([]domain.AudioEvent{{Start: 299, End: 300, Kind: "laughter", Score: .5}}, part)
	if len(all) != 1 || all[0].Start != 299 || all[0].End != 302 || all[0].Score != .7 {
		t.Fatal(all)
	}
	Offset(part, 3)
	all = Append(all, part)
	if len(all) != 2 {
		t.Fatal("joined across reconnect gap")
	}
	speech := []domain.Cue{{Start: 296, Text: "before"}, {Start: 301, Text: "after"}}
	got := Annotate(speech, all)
	if len(got) != 4 || !strings.Contains(got[1].Text, locale.Media.Laughter) || got[2].Text != "after" || speech[1].Text != "after" {
		t.Fatal(got, speech)
	}
}
