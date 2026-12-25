package analysis

import (
	"strings"
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/service/captions"
	"yt-marker/internal/testutil"
)

func TestRulePreselectionKeepsOriginalEvidence(t *testing.T) {
	sample := matchingSample(t)
	c := []domain.Cue{{Start: 2, End: 4, Text: sample.Start}, {Start: 4, End: 6, Text: sample.End}, {Start: 310, End: 312, Text: "Save this bit"}}
	semantic := testRule("Clip request")
	filtered := testRule("Handoff")
	filtered.Keywords = sample.Keyword
	rules := []domain.ExtractionRule{semantic, filtered}
	units := ruleUnits(c, scanBlocks(c), rules, captions.MatchKey)
	if len(units) != 2 || len(units[0].rules) != 2 || len(units[1].rules) != 1 || units[1].rules[0].Name != semantic.Name {
		t.Fatal(units)
	}
	msg := string(units[0].block.message(c, ""))
	if !strings.Contains(msg, sample.Start) || !strings.Contains(msg, sample.End) || strings.Contains(msg, sample.Traditional) {
		t.Fatal(msg)
	}
	old := ruleUnits(c, scanBlocks(c), rules, captions.Normalize)
	if len(old) != 2 || len(old[0].rules) != 1 {
		t.Fatal("legacy unit selection changed")
	}
}

func TestKeywordWordTiming(t *testing.T) {
	sample := matchingSample(t)
	c := []domain.Cue{{Start: 10, End: 16, Text: sample.Line, Words: []domain.Word{{Word: sample.Prefix, Start: 10}, {Word: sample.Audience, Start: 12}, {Word: sample.Handoff, Start: 14}}}}
	hits := Candidates(c, sample.Keyword, false)
	if len(hits) != 1 || hits[0].At != 12 || !hits[0].Precise || hits[0].Text != c[0].Text {
		t.Fatal(hits)
	}
	if hits = Candidates([]domain.Cue{{Text: sample.Mark}}, "", false); len(hits) != 1 || hits[0].Type != "mark" {
		t.Fatal(hits)
	}
}

type matchingFixture struct {
	Keyword, Start, End, Traditional, Line, Audience, Handoff, Mark, Prefix string
}

func matchingSample(t *testing.T) matchingFixture {
	t.Helper()
	var sample matchingFixture
	testutil.LoadJSON(t, "matching.json", &sample)
	return sample
}
