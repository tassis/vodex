package transcription

import (
	"context"
	"testing"

	"yt-marker/internal/domain"
)

func TestVADSilentAndCancelled(t *testing.T) {
	pcm := make([]byte, BytesPerSecond*2)
	r := Recognizer{}
	for _, live := range []bool{false, true} {
		// There is deliberately no database or ASR endpoint for this job.
		rows, err := r.PCM(context.Background(), pcm, "silent", live)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 0 {
			t.Fatal(rows)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SpeechRanges(ctx, pcm); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestVADOffsets(t *testing.T) {
	pcm := make([]byte, BytesPerSecond*32)
	spans := []Span{{BytesPerSecond, BytesPerSecond * 3}, {BytesPerSecond * 29, BytesPerSecond * 31}}
	for i, span := range spans {
		pcm[span.Start] = byte(i + 1)
	}
	rows, err := TranscribeSpans(pcm, spans, func(i int, wav []byte) ([]domain.Cue, error) {
		if len(wav) != BytesPerSecond*2+44 || string(wav[:4]) != "RIFF" || wav[44] != byte(i+1) {
			t.Fatal("wrong PCM excerpt")
		}
		return []domain.Cue{{Start: .25, End: 2.5, Words: []domain.Word{{Start: .5}}}, {Start: 2.1, End: 2.5}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Start != 1.25 || rows[1].Start != 29.25 || rows[1].End != 31 || rows[1].Words[0].Start != 29.5 {
		t.Fatal(rows)
	}
}
