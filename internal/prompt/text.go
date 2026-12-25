// Package prompt builds model instructions from the embedded prompt resources.
package prompt

import (
	"encoding/json"
	"fmt"

	"yt-marker/assets/prompts"
	"yt-marker/internal/domain"
)

// DefaultRules returns a fresh copy for each profile.
func DefaultRules() ([]domain.ExtractionRule, error) {
	var rules []domain.ExtractionRule
	err := json.Unmarshal(prompts.DefaultRules(), &rules)
	return rules, err
}

// Keep the editorial guidance versioned with the engine for queued jobs.
var (
	timelineStyle = "\n" + prompts.Text("timeline-style")
	chapterStyle  = "\n" + prompts.Text("chapter-style")
	Polish        = fmt.Sprintf(prompts.Text("polish"), timelineStyle)
	Chat          = prompts.Text("chat")
	Decision      = prompts.Text("decision")
)
