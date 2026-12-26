package app

import (
	"vodex/internal/domain"
	"vodex/internal/service/sound"
	"vodex/internal/service/transcription"
)

func (j *job) recognizer() transcription.Recognizer {
	return transcription.Recognizer{
		Backend:      j.backend,
		DetectSounds: j.detectSounds,
		Model:        j.cfg.ASR,
		DisableVAD:   j.cfg.DisableVAD,
		Attempt: func(step string, request func() error) error {
			return j.infer("transcribe", step, request)
		},
	}
}

func (j *job) loadLiveSounds(producer int64, count int) error {
	if !j.detectSounds {
		return nil
	}
	j.track = &domain.AudioTrack{Model: sound.Model, Events: []domain.AudioEvent{}}
	for i := range count {
		part, err := j.files.LiveSounds(producer, i)
		if err != nil {
			return err
		}
		j.track.Events = sound.Append(j.track.Events, part)
	}
	return nil
}

func (j *job) hasSounds() bool { return j.track != nil && len(j.track.Events) > 0 }
