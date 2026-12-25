package analysis

import (
	"strings"
	"testing"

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
	return domain.ExtractionRule{Name: name, Enabled: true, Before: 3, After: 2, Color: "blue", Prompt: "找出觀眾接手主持的交接片段，勿推測身分。"}
}

func TestRuleCoverage(t *testing.T) {
	p := profile.Standard()
	r := testRule("交接")
	p.Rules = []domain.ExtractionRule{r, r}
	if p.Validate() == nil {
		t.Fatal("accepted duplicate names")
	}
	p.Rules[1].Name = "剪輯"
	p.Rules[1].Keywords = "短片，剪"
	disabled := testRule("停用")
	disabled.Enabled = false
	p.Rules = append(p.Rules, disabled)
	must(t, p.Validate())
	c := []domain.Cue{{Start: 1, End: 2, Text: "來代班"}, {Start: 3, End: 4, Text: "幫忙剪一下"}, {Start: 321, End: 322, Text: "其他內容"}}
	units := ruleUnits(c, scanBlocks(c), p.Rules, captions.MatchKey)
	if len(units) != 2 || len(units[0].rules) != 2 || len(units[1].rules) != 1 {
		t.Fatal(units)
	}
	u := units[0]
	raw := `{"events":[{"tags":["交接"],"from":1,"focus":2,"to":2,"summary":"代班"},{"tags":["剪輯"],"from":1,"focus":2,"to":2,"summary":"喊剪"}]}`
	events, e := u.decode(c, u.block, raw)
	must(t, e)
	j := Run{View: &domain.Timeline{}}
	j.mergeUnit(events, "commands")
	if len(j.View.Markers) != 1 || j.View.Markers[0].At != 3 || j.View.Markers[0].Category != "交接、剪輯" {
		t.Fatal(j.View.Markers)
	}
	for _, bad := range []string{strings.ReplaceAll(raw, "交接", "停用"), strings.ReplaceAll(raw, `"focus":2`, `"focus":3`)} {
		if _, e = u.decode(c, u.block, bad); e == nil {
			t.Fatal("accepted invalid rule evidence")
		}
	}
}

func TestRuleContextOwnership(t *testing.T) {
	c := []domain.Cue{{Start: 299, End: 300, Text: "前一段"}, {Start: 301, End: 302, Text: "本段開頭"}, {Start: 599, End: 600, Text: "本段結尾"}, {Start: 601, End: 602, Text: "下一段"}}
	u := ruleUnit{rules: []domain.ExtractionRule{testRule("交接")}}
	b := scanBlock{lo: 0, first: 1, end: 3, hi: 4}
	const raw = `{"events":[
 {"tags":["交接"],"summary":"先前","from":1,"focus":1,"to":2},
 {"tags":["交接"],"summary":"這一次","from":1,"focus":2,"to":4},
 {"tags":["交接"],"summary":"又一次","from":3,"focus":3,"to":4},
 {"tags":["交接"],"summary":"之後","from":3,"focus":4,"to":4}
 ]}`
	got, err := u.decode(c, b, raw)
	must(t, err)
	if len(got) != 2 || got[0].At != 301 || got[1].At != 599 || got[0].Excerpt.Start != 299 || got[1].Excerpt.End != 602 {
		t.Fatal(got)
	}
	const next = `{"events":[{"tags":["交接"],"summary":"之後","from":3,"focus":4,"to":4}]}`
	got, err = u.decode(c, b, next)
	must(t, err)
	if len(got) != 0 {
		t.Fatal("context-only event leaked", got)
	}
	got, err = u.decode(c, scanBlock{lo: 2, first: 3, end: 4, hi: 4}, `{"events":[{"tags":["交接"],"summary":"之後","from":1,"focus":2,"to":2}]}`)
	must(t, err)
	if len(got) != 1 || got[0].At != 601 {
		t.Fatal("owning block lost event", got)
	}
	for _, tc := range []struct{ old, new, want string }{
		{`"focus":2`, `"focus":0`, "focus"},
		{`"focus":2`, `"focus":5`, "focus"},
		{`"to":4`, `"to":5`, "to"},
		{`"summary":"這一次"`, `"summary":""`, "summary"},
		{`"tags":["交接"]`, `"tags":[]`, "tags"},
		{`"tags":["交接"]`, `"tags":["其他"]`, "tags"},
	} {
		if _, err := u.decode(c, b, strings.ReplaceAll(raw, tc.old, tc.new)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %s, got %v", tc.want, err)
		}
	}
}
