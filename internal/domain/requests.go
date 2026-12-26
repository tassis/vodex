package domain

import (
	"errors"

	"vodex/assets/locale"
)

type JobRequest struct {
	URL, Name, Mode, Subtitle string
	Models                    *Selection
}

type Guide struct {
	ID, Version    int64
	Title, Vid     string
	Final, Partial bool
	View           Timeline
}

var ErrGuideNotFound = errors.New(locale.API.AnalysisNotFound)

type DownloadProgress struct {
	Bytes          int64   `json:"bytes"`
	Total          int64   `json:"total,omitempty"`
	Estimated      bool    `json:"estimated,omitempty"`
	BytesPerSecond float64 `json:"bytesPerSecond,omitempty"`
	IdleSeconds    int64   `json:"idleSeconds"`
}

type Task struct {
	Download   *DownloadProgress `json:"download,omitempty"`
	TaskID     int64             `json:"taskId"`
	AnalysisID int64             `json:"analysisId"`
	State      string            `json:"state"`
	Phase      string            `json:"phase"`
	Stage      string            `json:"stage"`
	Progress   int               `json:"progress"`
	EventCount int64             `json:"eventCount"`
}

var ErrTaskNotFound = errors.New(locale.API.TaskNotFound)
var ErrTaskInput = errors.New(locale.API.InvalidTask)

type ChatRequest struct {
	Polish   bool     `json:"polish,omitempty"`
	Question string   `json:"question"`
	Model    string   `json:"model"`
	Start    *float64 `json:"start,omitempty"`
	End      *float64 `json:"end,omitempty"`
	Target   int      `json:"target,omitempty"`
}

type Replacement struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Asset struct {
	ID       int64   `json:"id"`
	Vid      string  `json:"vid"`
	Title    string  `json:"title"`
	Source   string  `json:"source"`
	Lines    int     `json:"lines"`
	Duration float64 `json:"duration"`
}

type Recording struct {
	Pinned   bool    `json:"pinned"`
	ID       int64   `json:"id"`
	Vid      string  `json:"vid"`
	Title    string  `json:"title"`
	Duration float64 `json:"duration"`
	Bytes    int64   `json:"bytes"`
}

type TranscriptLine struct {
	Start   float64 `json:"start"`
	Text    string  `json:"text"`
	Suspect bool    `json:"suspect,omitempty"`
}
