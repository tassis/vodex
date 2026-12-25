package transcription

import (
	"context"
	"fmt"
	"time"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/media"
	"yt-marker/internal/store"
)

func (r Recognizer) CacheKey(endpoint string, duration float64) string {
	params := []any{endpoint, r.Model, duration}
	if !r.DisableVAD {
		params = append(params, "silero-v6-1")
	}
	return store.Signature(params)
}

// Decode four extra seconds on each side. Only cues starting in this
// five-minute chunk belong to it, even when they cross the next boundary.
func (r Recognizer) ArchiveChunk(ctx context.Context, ff, audio string, i int) ([]domain.Cue, error) {
	var part []domain.Cue
	start := max(0, i*300-4)

	pcm, e := media.Run(ctx, 3*time.Minute, ff, "-nostdin", "-v", "error", "-ss", fmt.Sprint(start), "-i", audio, "-t", fmt.Sprint((i+1)*300+4-start), "-vn", "-ac", "1", "-ar", "16000", "-f", "s16le", "pipe:1")
	if e != nil || len(pcm) < 2 {
		return nil, fmt.Errorf(locale.Media.DecodeFailed, i+1)
	}
	cues, e := r.PCM(ctx, pcm, fmt.Sprintf(locale.Media.Chunk, i+1), false)
	if e != nil {
		return nil, fmt.Errorf(locale.Media.ChunkFailed, i+1, e)
	}
	for _, q := range cues {
		q.Start += float64(start)
		q.End += float64(start)
		if q.Start < float64(i*300) || q.Start >= float64((i+1)*300) {
			continue
		}
		for k := range q.Words {
			q.Words[k].Start += float64(start)
		}
		part = append(part, q)
	}

	return part, nil
}
