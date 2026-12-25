package analysis

import (
	"strings"
	"testing"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/service/captions"
	"yt-marker/internal/service/profile"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}

func testRule(name string) domain.ExtractionRule {
	return domain.ExtractionRule{Name: name, Enabled: true, Before: 3, After: 2, Color: "blue", Prompt: "Find viewer handoffs without assuming who is speaking."}
}

func TestRuleCoverage(t *testing.T) {
	p := profile.Standard()
	r := testRule("Handoff")
	p.Rules = []domain.ExtractionRule{r, r}
	if p.Validate() == nil {
		t.Fatal("accepted duplicate names")
	}
	p.Rules[1].Name = "Clip"
	p.Rules[1].Keywords = "short,clip"
	disabled := testRule("Disabled")
	disabled.Enabled = false
	p.Rules = append(p.Rules, disabled)
	must(t, p.Validate())
	c := []domain.Cue{{Start: 1, End: 2, Text: "New host"}, {Start: 3, End: 4, Text: "Please clip this"}, {Start: 321, End: 322, Text: "Other content"}}
	units := ruleUnits(c, scanBlocks(c), p.Rules, captions.MatchKey)
	if len(units) != 2 || len(units[0].rules) != 2 || len(units[1].rules) != 1 {
		t.Fatal(units)
	}
	u := units[0]
	raw := `{"events":[{"tags":["Handoff"],"from":1,"focus":2,"to":2,"summary":"Substitute"},{"tags":["Clip"],"from":1,"focus":2,"to":2,"summary":"Clip request"}]}`
	events, e := u.decode(c, u.block, raw)
	must(t, e)
	j := Run{View: &domain.Timeline{}}
	j.mergeUnit(events, "commands")
	if len(j.View.Markers) != 1 || j.View.Markers[0].At != 3 || j.View.Markers[0].Category != "Handoff"+locale.Patterns.TagSeparator+"Clip" {
		t.Fatal(j.View.Markers)
	}
	for _, bad := range []string{strings.ReplaceAll(raw, "Handoff", "Disabled"), strings.ReplaceAll(raw, `"focus":2`, `"focus":3`)} {
		if _, e = u.decode(c, u.block, bad); e == nil {
			t.Fatal("accepted invalid rule evidence")
		}
	}
}

func TestRuleContextOwnership(t *testing.T) {
	c := []domain.Cue{{Start: 299, End: 300, Text: "Before"}, {Start: 301, End: 302, Text: "Start"}, {Start: 599, End: 600, Text: "End"}, {Start: 601, End: 602, Text: "After"}}
	u := ruleUnit{rules: []domain.ExtractionRule{testRule("Handoff")}}
	b := scanBlock{lo: 0, first: 1, end: 3, hi: 4}
	const raw = `{"events":[
 {"tags":["Handoff"],"summary":"Previous","from":1,"focus":1,"to":2},
 {"tags":["Handoff"],"summary":"Current","from":1,"focus":2,"to":4},
 {"tags":["Handoff"],"summary":"Again","from":3,"focus":3,"to":4},
 {"tags":["Handoff"],"summary":"Later","from":3,"focus":4,"to":4}
 ]}`
	got, err := u.decode(c, b, raw)
	must(t, err)
	if len(got) != 2 || got[0].At != 301 || got[1].At != 599 || got[0].Excerpt.Start != 299 || got[1].Excerpt.End != 602 {
		t.Fatal(got)
	}
	const next = `{"events":[{"tags":["Handoff"],"summary":"Later","from":3,"focus":4,"to":4}]}`
	got, err = u.decode(c, b, next)
	must(t, err)
	if len(got) != 0 {
		t.Fatal("context-only event leaked", got)
	}
	got, err = u.decode(c, scanBlock{lo: 2, first: 3, end: 4, hi: 4}, `{"events":[{"tags":["Handoff"],"summary":"Later","from":1,"focus":2,"to":2}]}`)
	must(t, err)
	if len(got) != 1 || got[0].At != 601 {
		t.Fatal("owning block lost event", got)
	}
	for _, tc := range []struct{ old, new, want string }{
		{`"focus":2`, `"focus":0`, "focus"},
		{`"focus":2`, `"focus":5`, "focus"},
		{`"to":4`, `"to":5`, "to"},
		{`"summary":"Current"`, `"summary":""`, "summary"},
		{`"tags":["Handoff"]`, `"tags":[]`, "tags"},
		{`"tags":["Handoff"]`, `"tags":["Other"]`, "tags"},
	} {
		if _, err := u.decode(c, b, strings.ReplaceAll(raw, tc.old, tc.new)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %s, got %v", tc.want, err)
		}
	}
}
