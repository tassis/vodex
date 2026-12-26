package store

import (
	"fmt"
	"path/filepath"

	"vodex/internal/domain"
)

func (f Files) PublishSounds(id string, track *domain.AudioTrack) error {
	if _, err := f.transcript(id); err != nil {
		return err
	}
	return Save(filepath.Join(string(f), "audio-events"), id, track)
}

func (f Files) Sounds(id string) (*domain.AudioTrack, error) {
	if _, err := f.transcript(id); err != nil {
		return nil, err
	}
	var track *domain.AudioTrack
	_, err := Load(filepath.Join(string(f), "audio-events"), id, &track)
	return track, err
}

// Only committed live chunk indices are read. Keeping the files separate
// lets older recordings resume without changing their speech checkpoints.
func (f Files) SaveLiveSounds(id int64, index int, events []domain.AudioEvent) error {
	return Save(f.JobDir(id), fmt.Sprintf("sounds-%06d", index), events)
}

func (f Files) LiveSounds(id int64, index int) ([]domain.AudioEvent, error) {
	var events []domain.AudioEvent
	_, err := Load(f.JobDir(id), fmt.Sprintf("sounds-%06d", index), &events)
	return events, err
}
