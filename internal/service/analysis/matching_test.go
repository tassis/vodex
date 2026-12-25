package analysis

import (
	"strings"
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/service/captions"
)

func TestRulePreselectionKeepsOriginalEvidence(t *testing.T) {
	c := []domain.Cue{{Start: 2, End: 4, Text: "请观"}, {Start: 4, End: 6, Text: "众代班"}, {Start: 310, End: 312, Text: "這段幫我留著"}}
	semantic := testRule("剪輯請求")
	filtered := testRule("交接")
	filtered.Keywords = "觀眾代班"
	rules := []domain.ExtractionRule{semantic, filtered}
	units := ruleUnits(c, scanBlocks(c), rules, captions.MatchKey)
	if len(units) != 2 || len(units[0].rules) != 2 || len(units[1].rules) != 1 || units[1].rules[0].Name != semantic.Name {
		t.Fatal(units)
	}
	msg := string(units[0].block.message(c, ""))
	if !strings.Contains(msg, "请观") || !strings.Contains(msg, "众代班") || strings.Contains(msg, "觀") {
		t.Fatal(msg)
	}
	old := ruleUnits(c, scanBlocks(c), rules, captions.Normalize)
	if len(old) != 2 || len(old[0].rules) != 1 {
		t.Fatal("legacy unit selection changed")
	}
}

func TestKeywordWordTiming(t *testing.T) {
	c := []domain.Cue{{Start: 10, End: 16, Text: "ＡＢ，观众代班", Words: []domain.Word{{Word: "ＡＢ，", Start: 10}, {Word: "观众", Start: 12}, {Word: "代班", Start: 14}}}}
	hits := Candidates(c, "觀眾代班", false)
	if len(hits) != 1 || hits[0].At != 12 || !hits[0].Precise || hits[0].Text != c[0].Text {
		t.Fatal(hits)
	}
	if hits = Candidates([]domain.Cue{{Text: "做個記號"}}, "", false); len(hits) != 1 || hits[0].Type != "mark" {
		t.Fatal(hits)
	}
}
