package prompt

import (
	"errors"
	"strings"
	"testing"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/testutil"
)

func TestProfilePrompts(t *testing.T) {
	expected := promptExpectations(t)
	p := domain.Profile{Detail: locale.Profile.Standard, ChapterPrompt: "Keep each match start", Preference: "Big comeback", Full: true}
	chapter := Unit(&p, "chapter", 6, 15)
	if !strings.Contains(chapter, p.ChapterPrompt) || !strings.Contains(chapter, expected.LiveWindow) || strings.Contains(chapter, expected.ArchiveWindow) || strings.Contains(chapter, p.Preference) {
		t.Fatal(chapter)
	}
	highlight := Unit(&p, "highlight", 6, 0)
	if !strings.Contains(highlight, p.Preference) || strings.Contains(highlight, p.ChapterPrompt) {
		t.Fatal(highlight)
	}
	for _, key := range []string{"chapter", "commands", "highlight"} {
		text := Final(RetryUnit(Unit(&p, key, 6, 0), errors.New("Format error")))
		if !strings.Contains(text, "Format error") || strings.Count(text, "/no_think") != 1 {
			t.Fatal(key)
		}
	}
}

func TestRuleInstructions(t *testing.T) {
	expected := promptExpectations(t)
	rules, err := DefaultRules()
	if err != nil || len(rules) < 2 {
		t.Fatal(rules, err)
	}
	rules[0].Name = "New host"
	text := Rules(rules, 6, 0)
	if !strings.Contains(text, rules[0].Name) || !strings.Contains(text, "focus") {
		t.Fatal(text)
	}
	original, err := DefaultRules()
	if err != nil || original[0].Name == rules[0].Name {
		t.Fatal("shared mutable default rules")
	}
	retry := RetryRules(text, errors.New("Invalid line"), 2, 5)
	if !strings.Contains(retry, expected.RetryRange) || !strings.Contains(retry, "Invalid line") {
		t.Fatal(retry)
	}
}

type expectations struct{ LiveWindow, ArchiveWindow, RetryRange string }

func promptExpectations(t *testing.T) expectations {
	t.Helper()
	var expected expectations
	testutil.LoadJSON(t, "expectations.json", &expected)
	return expected
}
