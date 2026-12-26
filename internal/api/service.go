// Package api adapts the application services to the web UI and automation clients.
package api

import (
	"context"

	"vodex/internal/domain"
	"vodex/internal/media"
	"vodex/internal/provider"
)

type Service interface {
	provider.Catalog
	TaskService
	JobService
	LibraryService
	AnalysisService
	ProfileService
	UpdateDownloader(ctx context.Context) (media.UpdateResult, error)
	CheckTools(ctx context.Context) ([]media.Status, error)
}

type TaskService interface {
	SubmitTask(ctx context.Context, url, mode string) (domain.Task, error)
	Task(ctx context.Context, id int64) (domain.Task, error)
	Guide(ctx context.Context, id int64) (domain.Guide, error)
}

type JobService interface {
	Enqueue(ctx context.Context, b domain.JobRequest) (int64, error)
	Jobs(ctx context.Context) ([]map[string]any, error)
	ChangeJob(ctx context.Context, id int64, action, url string) (bool, error)
	Results(ctx context.Context, id int64) ([]domain.Marker, error)
	Segment(ctx context.Context, id int64, i int) ([]domain.Phrase, error)
	Timeline(ctx context.Context, id int64) (domain.Timeline, error)
}

type LibraryService interface {
	Videos(ctx context.Context) ([]map[string]any, error)
	JudgeVersion(ctx context.Context, id int64, models domain.Selection) (int64, error)
	AudioLibrary(ctx context.Context) (map[string]any, error)
	DeleteAudio(ctx context.Context, id int64) (bool, error)
	PinAudio(ctx context.Context, id int64, pinned bool) (bool, error)
	TranscribeAudio(ctx context.Context, id int64, asr, request string) (int64, error)
	Transcript(ctx context.Context, id int64) ([]domain.Cue, error)
	AudioEvents(ctx context.Context, id int64) (*domain.AudioTrack, error)
	TranscriptLines(ctx context.Context, id int64) ([]domain.TranscriptLine, error)
	Transcripts(ctx context.Context) ([]domain.Asset, error)
	DeleteTranscript(ctx context.Context, id int64) (bool, error)
	DeleteVersion(ctx context.Context, id int64) (bool, error)
	RejudgeJob(ctx context.Context, jobID int64, models *domain.Selection) (int64, error)
	RejudgeAsset(ctx context.Context, id int64, models *domain.Selection) (int64, error)
}

type AnalysisService interface {
	ChatHistory(ctx context.Context, id int64) ([]map[string]any, error)
	AskChat(ctx context.Context, id int64, q domain.ChatRequest) (int64, error)
	ResolveChat(ctx context.Context, id, turnID int64, action string) (int64, error)
	CorrectText(ctx context.Context, jobID int64, pairs []domain.Replacement) (int64, error)
}

type ProfileService interface {
	Profiles(ctx context.Context) ([]domain.Profile, error)
	DeleteProfile(ctx context.Context, id int64) (bool, error)
	SaveProfile(ctx context.Context, p domain.Profile) (int64, error)
	ChooseProfile(ctx context.Context, id int64) (int64, error)
}
