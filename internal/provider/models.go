// Package provider defines the external capabilities used by application services.
package provider

import (
	"context"
	"errors"

	"yt-marker/internal/domain"
)

type Model struct {
	ID   string `json:"id"`
	Type string `json:"model_type"`
}

type Catalog interface {
	Models(ctx context.Context) ([]Model, error)
}

type Chat interface {
	Chat(ctx context.Context, model, instruction string, input []byte, maxTokens int) (string, error)
}

type Transcriber interface {
	Transcribe(ctx context.Context, model string, wav []byte) ([]domain.Cue, error)
}

type ModelProvider interface {
	Name() string
	Catalog
	Chat
	Transcriber
}

type temporary struct{ error }

func (t temporary) Unwrap() error { return t.error }

// Retryable marks a transient inference failure, including malformed model output.
func Retryable(err error) error { return temporary{err} }

func IsRetryable(err error) bool {
	_, ok := errors.AsType[temporary](err)
	return ok
}
