package analysis

import (
	"sort"

	"yt-marker/internal/domain"
)

// The longest enabled rule governs the shared release time for all passes.
func LiveBuffer(p *domain.Profile) int {
	after := 2
	if p.Commands {
		if p.Rules == nil {
			after = max(after, p.After)
		}
		for _, r := range p.Rules {
			if r.Enabled {
				after = max(after, r.After)
			}
		}
	}
	return after
}

// Count recorded time, not wall time. A gap can't supply missing context.
// If an utterance crosses a boundary, wait for its end plus the full buffer.
func LiveBoundary(v domain.Timeline, minutes, after int, c []domain.Cue) float64 {
	safe := v.Duration - float64(after*60)
	for i := len(v.LiveGaps) - 1; i >= 0; i-- {
		gap := v.LiveGaps[i]
		if gap.End <= safe {
			break
		}
		safe -= gap.End - gap.Start
	}
	width := float64(minutes * 60)
	cut := float64(int(max(0, safe)/width)) * width
	for cut > v.LiveThrough {
		i := sort.Search(len(c), func(i int) bool { return c[i].Start >= cut })
		if i == 0 || c[i-1].End <= safe {
			break
		}
		cut -= width
	}
	return max(cut, v.LiveThrough)
}

// Core boundaries use capture time. Long or dense windows still split at
// the normal input limits. Context may cross a boundary, ownership may not.
func liveBlocks(c []domain.Cue, minutes int, through float64) []scanBlock {
	core := c
	if through > 0 {
		core = c[:sort.Search(len(c), func(i int) bool { return c[i].Start >= through })]
	}
	blocks := scanBlocksFor(core, minutes*60)
	for i, b := range blocks {
		for b.lo > 0 && c[b.lo-1].End >= c[b.first].Start-180 {
			b.lo--
		}
		for b.hi < len(c) && c[b.hi].Start < c[b.end-1].End+120 {
			b.hi++
		}
		blocks[i] = b
	}
	return blocks
}

// A waiting analysis is claimed only when its producer has released a new
// complete window. On publication use the immutable transcript, including
// its tail, even if the original capture job has since been removed.
