package app

import "yt-marker/internal/service/transcription"

func (j *job) recognizer() transcription.Recognizer {
	return transcription.Recognizer{
		Backend:    j.backend,
		Model:      j.cfg.ASR,
		DisableVAD: j.cfg.DisableVAD,
		Attempt: func(step string, request func() error) error {
			return j.infer("transcribe", step, request)
		},
	}
}
