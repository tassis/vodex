package prompt

import (
	"errors"
	"strings"
	"testing"

	"yt-marker/internal/domain"
)

func TestProfilePrompts(t *testing.T) {
	p := domain.Profile{Detail: "標準", ChapterPrompt: "保留每場對戰的開始", Preference: "精彩逆轉", Full: true}
	chapter := Unit(&p, "chapter", 6, 15)
	if !strings.Contains(chapter, p.ChapterPrompt) || !strings.Contains(chapter, "15 分鐘") || strings.Contains(chapter, "每個區段最長約五分鐘") || strings.Contains(chapter, p.Preference) {
		t.Fatal(chapter)
	}
	highlight := Unit(&p, "highlight", 6, 0)
	if !strings.Contains(highlight, p.Preference) || strings.Contains(highlight, p.ChapterPrompt) {
		t.Fatal(highlight)
	}
	for _, key := range []string{"chapter", "commands", "highlight"} {
		text := Final(RetryUnit(Unit(&p, key, 6, 0), errors.New("格式錯誤")))
		if !strings.Contains(text, "格式錯誤") || strings.Count(text, "/no_think") != 1 {
			t.Fatal(key)
		}
	}
}

func TestRuleInstructions(t *testing.T) {
	rules, err := DefaultRules()
	if err != nil || len(rules) < 2 {
		t.Fatal(rules, err)
	}
	rules[0].Name = "換人代班"
	text := Rules(rules, 6, 0)
	if !strings.Contains(text, rules[0].Name) || !strings.Contains(text, "focus") {
		t.Fatal(text)
	}
	original, err := DefaultRules()
	if err != nil || original[0].Name == rules[0].Name {
		t.Fatal("shared mutable default rules")
	}
	retry := RetryRules(text, errors.New("行號錯誤"), 2, 5)
	if !strings.Contains(retry, "第 2 到 5 行") || !strings.Contains(retry, "行號錯誤") {
		t.Fatal(retry)
	}
}
