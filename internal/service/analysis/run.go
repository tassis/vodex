// Package analysis turns a transcript into a timeline, one resumable unit at a time.
package analysis

import (
	"yt-marker/internal/domain"
	"yt-marker/internal/provider"
)

// Progress connects one analysis pass to the job scheduler. Judge may retry
// the entire unit, including validation of the model response.
type Progress interface {
	Status(stage string, percent int) error
	SaveProgress() error
	Judge(step string, attempt func() error) error
}

// Run holds the selected models and timeline for one analysis pass.
type Run struct {
	Progress
	Backend       provider.Chat
	Selection     domain.Selection
	Endpoint, Dir string
	View          *domain.Timeline
}

func judge[T any](j *Run, step string, request func() (T, error)) (T, error) {
	var value T
	err := j.Judge(step, func() error {
		var err error
		value, err = request()
		return err
	})
	return value, err
}
