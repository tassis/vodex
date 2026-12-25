package prompt

import (
	"encoding/json"
	"fmt"

	"yt-marker/assets/prompts"
	"yt-marker/internal/domain"
)

var (
	rulePrompt    = unitRules + " " + prompts.Text("rules")
	semanticRules = "\n" + prompts.Text("semantic")
	intentRules   = "\n" + prompts.Text("intent")
)

func Rules(rules []domain.ExtractionRule, engine, minutes int) string {
	data, _ := json.Marshal(rules)
	prompt := rulePrompt + string(data)
	if engine >= 3 {
		prompt += semanticRules
	}
	if engine >= 4 {
		prompt += intentRules
	}
	if engine >= 6 {
		prompt += timelineStyle + prompts.Fragments.RuleReason
	}
	if minutes > 0 {
		prompt += liveUnitPrompt(minutes)
	}
	return prompt
}

func RetryRules(original string, e error, first, last int) string {
	return original + "\n" + fmt.Sprintf(prompts.Fragments.RetryRules, e, first, last)
}
