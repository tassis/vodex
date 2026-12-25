package domain

import (
	"strings"

	"yt-marker/assets/locale"
)

// Timeline is a durable view of partial work. Detailed text is paged separately
// so polling a long recording never downloads its entire transcript.
type Timeline struct {
	LiveThrough  float64                  `json:"liveThrough,omitempty"`
	Sections     map[string]*SectionState `json:"sections,omitempty"`
	LiveChunks   int                      `json:"liveChunks,omitempty"`
	LastAudio    int64                    `json:"lastAudio,omitempty"`
	LiveGaps     []Excerpt                `json:"liveGaps,omitempty"`
	AudioSeconds float64                  `json:"audioSeconds,omitempty"`
	WorkSeconds  float64                  `json:"workSeconds,omitempty"`
	Source       string                   `json:"source"`
	Duration     float64                  `json:"duration"`
	Total        int                      `json:"total"`
	Ready        int                      `json:"ready"`
	Lines        int                      `json:"lines"`
	AI           bool                     `json:"ai"`
	Reviewed     int                      `json:"reviewed"`
	ScanTotal    int                      `json:"scanTotal,omitempty"`
	Scanned      int                      `json:"scanned,omitempty"`
	Candidates   int                      `json:"candidates"`
	Markers      []Marker                 `json:"markers"`
}

// Only count unique source time. Overlap and network time cost wall time,
// but paused, failed and already-cached requests must not inflate the rate.
func (v *Timeline) Measure(i int, elapsed float64) {
	if elapsed <= 0 {
		return
	}
	v.AudioSeconds += min(300, v.Duration-float64(i*300))
	v.WorkSeconds += elapsed
}

type Phrase struct {
	Suspect bool    `json:"suspect,omitempty"`
	At      float64 `json:"at"`
	End     float64 `json:"end"`
	Text    string  `json:"text"`
}

type SectionState struct {
	State string `json:"state"`
	Ready int    `json:"ready"`
	Total int    `json:"total"`
	Error string `json:"error,omitempty"`
}

func (m Marker) Section() string {
	if m.Type == "chapter" || m.Type == "highlight" {
		return m.Type
	}
	return "commands"
}

type Marker struct {
	Tags     []string `json:"tags,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Category string   `json:"category,omitempty"`
	Title    string   `json:"title,omitempty"`
	Summary  string   `json:"summary,omitempty"`
	Excerpt  *Excerpt `json:"excerpt,omitempty"`

	Pending bool    `json:"pending,omitempty"`
	At      float64 `json:"at"`
	Type    string  `json:"type"`
	Text    string  `json:"text"`
	Precise bool    `json:"precise"`
}

type Excerpt struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

func (m *Marker) AddTag(name string) {
	for _, existing := range m.Tags {
		if existing == name {
			return
		}
	}
	m.Tags = append(m.Tags, name)
	m.Category = strings.Join(m.Tags, locale.Patterns.TagSeparator)
}
