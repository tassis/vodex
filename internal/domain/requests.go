package domain

import (
	"errors"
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

var ErrGuideNotFound = errors.New("找不到分析版本")

type Task struct {
	TaskID     int64  `json:"taskId"`
	AnalysisID int64  `json:"analysisId"`
	State      string `json:"state"`
	Phase      string `json:"phase"`
	Stage      string `json:"stage"`
	Progress   int    `json:"progress"`
	EventCount int64  `json:"eventCount"`
}

var ErrTaskNotFound = errors.New("找不到任務")
var ErrTaskInput = errors.New("無效的任務設定")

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
