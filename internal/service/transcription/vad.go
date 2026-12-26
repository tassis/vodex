// Package transcription detects speech and maps ASR timestamps to the recording clock.
package transcription

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	silerovad "github.com/vithnilica/go-silerovad"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/provider"
	"vodex/internal/service/sound"
)

// Byte offsets in 16 kHz mono signed 16-bit PCM. Never concatenate separated
// spans: ASR timestamps are relative to the start of each individual span.
const BytesPerSecond = 32000

type Span struct{ Start, End int }

func SpeechRanges(ctx context.Context, pcm []byte) ([]Span, error) {
	stream, err := silerovad.NewStream(16000)
	if err != nil {
		return nil, err
	}
	seg := silerovad.NewSegmenter(silerovad.SegmenterOptions{MinSilence: 300 * time.Millisecond})
	var ranges []Span
	start := 0
	closeSpan := func(end int) {
		if end-start < BytesPerSecond/5 {
			return
		}
		left, right := max(0, start-BytesPerSecond), min(len(pcm), end+BytesPerSecond)
		if n := len(ranges); n > 0 && left-ranges[n-1].End <= 10*BytesPerSecond {
			ranges[n-1].End = right
		} else {
			ranges = append(ranges, Span{left, right})
		}
	}
	process := func(probs []float32) {
		for _, p := range probs {
			if event, ok := seg.Next(p); ok {
				at := int(event.At/time.Millisecond) * 32
				if event.Start {
					start = at
				} else {
					closeSpan(at)
				}
			}
		}
	}
	for i := 0; i < len(pcm); i += BytesPerSecond {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		process(stream.PushPCM16(pcm[i:min(i+BytesPerSecond, len(pcm))]))
	}
	process(stream.Flush())
	if seg.Speaking() {
		closeSpan(len(pcm))
	}
	return ranges, nil
}

// Feed each continuous excerpt separately and keep the full recording clock.
func TranscribeSpans(pcm []byte, spans []Span, request func(int, []byte) ([]domain.Cue, error)) ([]domain.Cue, error) {
	var out []domain.Cue
	for i, span := range spans {
		rows, err := request(i, WAV(pcm[span.Start:span.End]))
		if err != nil {
			return nil, err
		}
		offset := float64(span.Start) / BytesPerSecond
		duration := float64(span.End-span.Start) / BytesPerSecond
		for _, q := range rows {
			if q.Start >= duration {
				continue
			}
			q.Start += offset
			q.End = min(q.End, duration) + offset
			for k := range q.Words {
				q.Words[k].Start = min(q.Words[k].Start, duration) + offset
			}
			out = append(out, q)
		}
	}
	return out, nil
}

// Recognizer decodes audio using the model selected for this transcript.
// Attempt schedules one request, including any retries, on the ASR lane.
type Recognizer struct {
	Backend      provider.Transcriber
	Model        string
	DisableVAD   bool
	DetectSounds bool
	Attempt      func(step string, request func() error) error
}

func (r Recognizer) PCM(ctx context.Context, pcm []byte, step string, live bool) ([]domain.Cue, error) {
	spans := []Span{{0, len(pcm)}}
	if !r.DisableVAD {
		var err error
		spans, err = SpeechRanges(ctx, pcm)
		if err != nil {
			return nil, fmt.Errorf(locale.Media.VADFailed, err)
		}
	}
	return TranscribeSpans(pcm, spans, func(i int, wav []byte) ([]domain.Cue, error) {
		label := step
		if len(spans) > 1 {
			label += fmt.Sprintf(locale.Media.VoiceSpan, i+1, len(spans))
		}
		var out []domain.Cue
		err := r.Attempt(label, func() error {
			requestCtx := ctx
			if live {
				var cancel context.CancelFunc
				requestCtx, cancel = context.WithTimeout(ctx, 90*time.Second)
				defer cancel()
			}
			var e error
			out, e = r.Backend.Transcribe(requestCtx, r.Model, wav)
			return e
		})
		return out, err
	})
}

func WAV(pcm []byte) []byte {
	// Package the captured 16 kHz mono PCM for the same multipart API as VOD.
	h := make([]byte, 44+len(pcm))
	copy(h, "RIFF")
	put := func(i, n int) { binary.LittleEndian.PutUint32(h[i:], uint32(n)) }
	put(4, len(h)-8)
	copy(h[8:], "WAVEfmt ")
	put(16, 16)
	put(20, 0x10001)
	put(24, 16000)
	put(28, 32000)
	put(32, 0x100002)
	copy(h[36:], "data")
	put(40, len(pcm))
	copy(h[44:], pcm)
	return h
}

// Recognize runs the acoustic classifier on the original PCM independently
// of speech segmentation. Archive overlap belongs only to ASR.
func (r Recognizer) Recognize(ctx context.Context, pcm, core []byte, step string, live bool) ([]domain.Cue, []domain.AudioEvent, error) {
	if !r.DetectSounds {
		rows, err := r.PCM(ctx, pcm, step, live)
		return rows, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var events []domain.AudioEvent
	var detectErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		events, detectErr = sound.Detect(ctx, core)
	}()
	rows, err := r.PCM(ctx, pcm, step, live)
	if err != nil {
		cancel()
	}
	<-done
	if err != nil {
		return nil, nil, err
	}
	return rows, events, detectErr
}
