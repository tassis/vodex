package analysis

import (
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/service/profile"
)

func TestLiveWindowContext(t *testing.T) {
	p, err := profile.Factory()
	must(t, err)
	if LiveBuffer(&p) != 2 {
		t.Fatal("default after")
	}
	p.Rules[0].After = 5
	if LiveBuffer(&p) != 5 {
		t.Fatal("longest enabled rule")
	}
	p.Rules[0].Enabled = false
	if LiveBuffer(&p) != 2 {
		t.Fatal("disabled rule delayed stream")
	}
	for _, tc := range []struct {
		duration, end float64
		gap           []domain.Excerpt
		want          float64
	}{
		{719, 599, nil, 0}, {720, 600, nil, 600}, {720, 605, nil, 0}, {725, 605, nil, 600},
		{780, 599, []domain.Excerpt{{Start: 620, End: 700}}, 0}, {800, 599, []domain.Excerpt{{Start: 620, End: 700}}, 600},
	} {
		if n := LiveBoundary(domain.Timeline{Duration: tc.duration, LiveGaps: tc.gap}, 10, 2, []domain.Cue{{Start: 598, End: tc.end}}); n != tc.want {
			t.Errorf("%+v got %v", tc, n)
		}
	}
	c := []domain.Cue{{Start: 1, End: 2}, {Start: 430, End: 434}, {Start: 599, End: 600}, {Start: 600, End: 601}, {Start: 715, End: 718}, {Start: 810, End: 820}}
	b := liveBlocks(c, 10, 600)
	if len(b) != 1 || b[0].end != 3 || b[0].hi != 5 {
		t.Fatal(b)
	}
	all := liveBlocks(c, 10, 0)
	if len(all) != 2 || all[0] != b[0] || all[1].lo != 1 {
		t.Fatal(all)
	}
}
