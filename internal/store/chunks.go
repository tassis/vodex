package store

import (
	"errors"
	"fmt"
	"path/filepath"

	"vodex/assets/locale"
	"vodex/internal/domain"
)

func (f Files) JobDir(id int64) string { return filepath.Join(string(f), "work", fmt.Sprint(id)) }

type SpeechChunk struct {
	Identity string
	Elapsed  float64
	Cues     []domain.Cue
	Events   []domain.AudioEvent
}

func ChunkName(i int) string { return fmt.Sprintf("asr-%06d", i) }

// Only read chunks committed by the producer's saved timeline.
func (f Files) SaveLive(id int64, i int, c []domain.Cue) error {
	return Save(f.JobDir(id), fmt.Sprintf("live-%06d", i), c)
}

func (f Files) LiveCues(id int64, count int) ([]domain.Cue, error) {
	var cues []domain.Cue
	for i := 0; i < count; i++ {
		var part []domain.Cue
		ok, err := Load(f.JobDir(id), fmt.Sprintf("live-%06d", i), &part)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errors.New(locale.Job.MissingLiveChunk)
		}
		cues = append(cues, part...)
	}
	return cues, nil
}
