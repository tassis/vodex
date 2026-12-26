// Package prompt builds model instructions from the embedded prompt resources.
package prompt

import (
	"encoding/json"
	"fmt"
	"strings"

	"vodex/assets/prompts"
	"vodex/internal/domain"
)

// DefaultRules returns a fresh copy for each profile.
func DefaultRules() ([]domain.ExtractionRule, error) {
	var rules []domain.ExtractionRule
	err := json.Unmarshal(prompts.DefaultRules(), &rules)
	return rules, err
}

// Keep the editorial guidance versioned with the engine for queued jobs.
var (
	sharedTemplate = prompts.Text("shared")
	timelineStyle  = "\n" + prompts.Text("timeline-style")
	chapterStyle   = "\n" + prompts.Text("chapter-style")
	Polish         = fmt.Sprintf(prompts.Text("polish"), timelineStyle)
	Chat           = prompts.Text("chat")
	Decision       = prompts.Text("decision")
)

// Keep the task's own output contract and model control suffix last.
func WithShared(instruction, shared string) string {
	shared = strings.TrimSpace(shared)
	if shared == "" {
		return instruction
	}
	return fmt.Sprintf(sharedTemplate, shared) + "\n\n" + instruction
}
