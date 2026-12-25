package analysis

import (
	"reflect"
	"testing"

	"yt-marker/internal/domain"
)

func TestSinglePassModelLists(t *testing.T) {
	c := []domain.Cue{{Start: 1, End: 2, Text: "Handoff"}}
	b := scanBlocks(c)[0]
	u := ruleUnit{block: b, rules: []domain.ExtractionRule{testRule("Handoff")}}
	for _, tc := range []struct{ key, field, list string }{
		{"highlight", "highlights", `[{"title":"Handoff","summary":"Substitute","from":1,"focus":1,"to":1}]`},
		{"chapter", "chapters", `[{"title":"Intro","summary":"Handoff","from":1}]`},
		{"commands", "commands", `[{"type":"mark","summary":"Handoff","from":1,"focus":1,"to":1}]`},
		{"rule", "events", `[{"tags":["Handoff"],"summary":"Substitute","from":1,"focus":1,"to":1}]`},
	} {
		t.Run(tc.key, func(t *testing.T) {
			decode := func(raw string) ([]domain.Marker, error) {
				if tc.key == "rule" {
					return u.decode(c, b, raw)
				}
				return b.decodeUnit(c, tc.key, raw)
			}
			wrap := func(value string) string { return `{"` + tc.field + `":` + value + `}` }
			want, err := decode(wrap(tc.list))
			must(t, err)
			if len(want) != 1 {
				t.Fatal(want)
			}
			for _, raw := range []string{tc.list, "<think>[]</think>\n```JSON\n" + tc.list + "\n```", "\n```json\n" + wrap(tc.list) + "\n```"} {
				got, err := decode(raw)
				must(t, err)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("%s: %+v", raw, got)
				}
			}
			for _, raw := range []string{"```json\n[]\n```", "[ ]", wrap("[]")} {
				got, err := decode(raw)
				if (err != nil) != (tc.key == "chapter") || len(got) != 0 {
					t.Fatalf("%s: %+v %v", raw, got, err)
				}
			}
			for _, raw := range []string{"", "null", "{}", "[null]", "[{}]", "[] []", "[", "[1]", "[{}", "[{\"focus\":99}]", "\x60\x60\x60json\n[]", `{"other":[]}`, wrap("null"), wrap("{}"), wrap(`[{"from":"1"}]`)} {
				if _, err := decode(raw); err == nil {
					t.Errorf("accepted %q", raw)
				}
			}
		})
	}
}

func TestBareHighlightStillChecksEvidence(t *testing.T) {
	c := []domain.Cue{{Start: 1, End: 2, Text: "Quote"}}
	b := scanBlocks(c)[0]
	if _, err := b.decodeUnit(c, "highlight", `[{"title":"test","summary":"Out of range","from":1,"focus":1,"to":2}]`); err == nil {
		t.Fatal("accepted invalid citation")
	}
}
