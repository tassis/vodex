package prompt

import (
	"fmt"
	"strings"

	"vodex/assets/locale"
	"vodex/assets/prompts"
	"vodex/internal/domain"
)

var (
	unitRules         = prompts.Text("unit")
	chapterTemplate   = prompts.Text("chapter")
	highlightTemplate = prompts.Text("highlight")
	commandTemplate   = prompts.Text("commands")
	chapterSpans      = map[string]string{
		locale.Profile.Coarse:   prompts.Fragments.CoarseSpan,
		locale.Profile.Standard: prompts.Fragments.StandardSpan,
		locale.Profile.Detailed: prompts.Fragments.DetailedSpan,
	}
)

func commandRules(p *domain.Profile) string {
	return "\n" + fmt.Sprintf(prompts.Fragments.CommandRules, p.Prompt, p.Categories)
}

func Unit(p *domain.Profile, key string, engine, minutes int) string {
	prompt := unitRules
	switch key {
	case "chapter":
		duration := prompts.Fragments.ArchiveDuration
		if minutes > 0 {
			duration = ""
		}
		prompt += fmt.Sprintf(chapterTemplate, duration, p.Detail, chapterSpans[p.Detail])
		if p.ChapterPrompt != "" {
			prompt += " " + prompts.Fragments.ChapterExtra + p.ChapterPrompt
		}
	case "highlight":
		prompt += fmt.Sprintf(highlightTemplate, p.Threshold, p.Preference)
	case "commands":
		if p.Full {
			prompt += fmt.Sprintf(commandTemplate, commandRules(p))
		} else {
			prompt = strings.TrimSuffix(Decision, "/no_think") + commandRules(p)
		}
	}
	if engine >= 6 {
		prompt += timelineStyle
		if key == "chapter" {
			prompt += chapterStyle
		}
	}
	if minutes > 0 {
		prompt += liveUnitPrompt(minutes)
	}
	return WithShared(prompt, p.SharedPrompt)
}

func Final(instruction string) string { return instruction + " /no_think" }

func RetryUnit(original string, err error) string {
	return original + "\n" + prompts.Fragments.RetryUnit + err.Error()
}

func liveUnitPrompt(minutes int) string {
	return fmt.Sprintf(prompts.Fragments.LiveUnit, minutes)
}
