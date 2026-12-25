package captions

import (
	"testing"

	"yt-marker/internal/testutil"
)

func TestSearchKeys(t *testing.T) {
	var sample struct {
		Pairs    [][2]string
		Keywords string
	}
	testutil.LoadJSON(t, "matching.json", &sample)

	for _, pair := range sample.Pairs {
		if MatchKey(pair[0]) == "" || MatchKey(pair[0]) != MatchKey(pair[1]) {
			t.Errorf("not equivalent: %q vs %q", pair[0], pair[1])
		}
	}
	terms := KeywordKeys(sample.Keywords, MatchKey)
	if len(terms) != 2 {
		t.Fatal(terms)
	}
}
