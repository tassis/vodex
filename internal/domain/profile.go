// Package domain contains values shared by the workbench, workers and API.
package domain

import (
	"errors"
	"strings"
	"unicode/utf8"

	"vodex/assets/locale"
)

// A task pins model IDs, never the API credential.
type Selection struct {
	DetectSounds bool     `json:"detectSounds,omitempty"`
	LiveMinutes  int      `json:"liveMinutes,omitempty"`
	VAD          bool     `json:"vad,omitempty"`
	EditedFrom   int64    `json:"editedFrom,omitempty"`
	ChatModel    string   `json:"chatModel,omitempty"`
	Profile      *Profile `json:"profile,omitempty"`
	Workflow     bool     `json:"workflow,omitempty"`
	Version      int64    `json:"-"`
	Request      string   `json:"request,omitempty"`
	Engine       int      `json:"engine,omitempty"`
	KeepAudio    bool     `json:"keepAudio,omitempty"`
	Recording    int64    `json:"recording,omitempty"`
	Discover     bool     `json:"discover,omitempty"`
	Before       int      `json:"before,omitempty"`
	After        int      `json:"after,omitempty"`

	Only bool   `json:"only,omitempty"`
	ASR  string `json:"asr"`
	LLM  string `json:"llm"`
	AI   bool   `json:"ai"`
}

func (m *Selection) Defaults() {
	if !m.AI {
		return
	}
	if m.Before < 1 || m.Before > 5 {
		m.Before = 3
	}
	if m.After < 1 || m.After > 5 {
		m.After = 2
	}
}

// Store the effective rules with each analysis. Editing a preset never changes
// a queued request, including requests waiting for their source transcript.
type Profile struct {
	ProfileContent
	ID      int64  `json:"id"`
	Default bool   `json:"default"`
	Builtin bool   `json:"builtin,omitempty"`
	ETag    string `json:"etag,omitempty"`
}

// ProfileContent is the portable document. The file name and the local
// default selection are independent of its analysis rules.
type ProfileContent struct {
	SharedPrompt  string           `json:"sharedPrompt,omitempty"`
	Rules         []ExtractionRule `json:"rules"`
	ChapterPrompt string           `json:"chapterPrompt,omitempty"`
	Name          string           `json:"name"`
	Commands      bool             `json:"commands"`
	Full          bool             `json:"full"`
	Prompt        string           `json:"prompt"`
	Categories    string           `json:"categories"`
	Keywords      string           `json:"keywords"`
	Before        int              `json:"before"`
	After         int              `json:"after"`
	Highlights    bool             `json:"highlights"`
	Preference    string           `json:"preference"`
	Threshold     string           `json:"threshold"`
	Chapters      bool             `json:"chapters"`
	Detail        string           `json:"detail"`
}

func (p *Profile) Validate() error {
	p.Name = strings.TrimSpace(p.Name)
	p.SharedPrompt = strings.TrimSpace(p.SharedPrompt)
	if utf8.RuneCountInString(p.SharedPrompt) > 2000 {
		return errors.New(locale.Profile.SharedTooLong)
	}
	if p.Name == "" || len(p.Name) > 200 {
		return errors.New(locale.Profile.NameRequired)
	}
	if err := p.validateRules(); err != nil {
		return err
	}
	if !p.Commands && !p.Highlights && !p.Chapters {
		return errors.New(locale.Profile.NeedAnalysis)
	}
	if p.Before < 1 || p.Before > 5 || p.After < 1 || p.After > 5 {
		return errors.New(locale.Profile.InvalidContext)
	}
	if p.Detail != locale.Profile.Coarse && p.Detail != locale.Profile.Standard && p.Detail != locale.Profile.Detailed {
		return errors.New(locale.Profile.InvalidDetail)
	}
	if p.Threshold != locale.Profile.Lenient && p.Threshold != locale.Profile.Standard && p.Threshold != locale.Profile.Strict {
		return errors.New(locale.Profile.InvalidThreshold)
	}
	if len(p.ChapterPrompt) > 4000 || len(p.Prompt) > 12000 || len(p.Preference) > 4000 || len(p.Keywords) > 2000 || len(p.Categories) > 500 {
		return errors.New(locale.Profile.TooLong)
	}
	return nil
}

type ExtractionRule struct {
	Name     string `json:"name"`
	Prompt   string `json:"prompt"`
	Color    string `json:"color"`
	Enabled  bool   `json:"enabled"`
	Keywords string `json:"keywords"`
	Before   int    `json:"before"`
	After    int    `json:"after"`
}

func (p *Profile) validateRules() error {
	if p.Rules == nil {
		return nil
	} // Preserve the original engine for historical snapshots.
	if len(p.Rules) > 40 {
		return errors.New(locale.Profile.TooManyRules)
	}
	seen := map[string]bool{}
	p.Commands = false
	p.Full = true
	for i := range p.Rules {
		r := &p.Rules[i]
		r.Name = strings.TrimSpace(r.Name)
		r.Prompt = strings.TrimSpace(r.Prompt)
		r.Keywords = strings.TrimSpace(r.Keywords)
		if r.Name == "" || len(r.Name) > 240 || len(r.Prompt) > 4500 || len(r.Keywords) > 500 {
			return errors.New(locale.Profile.InvalidRule)
		}
		if seen[r.Name] {
			return errors.New(locale.Profile.DuplicateRule)
		}
		seen[r.Name] = true
		if r.Before < 1 || r.Before > 5 || r.After < 1 || r.After > 5 {
			return errors.New(locale.Profile.InvalidRuleContext)
		}
		switch r.Color {
		case "purple", "blue", "green", "orange", "pink":
		default:
			r.Color = "purple"
		}
		if r.Enabled {
			p.Commands = true
		}
	}
	return nil
}
