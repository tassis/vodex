package analysis

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/prompt"
	"yt-marker/internal/service/captions"
	"yt-marker/internal/store"
)

var clip = regexp.MustCompile(locale.Patterns.Clip)
var mark = regexp.MustCompile(locale.Patterns.Mark)
var neg = regexp.MustCompile(locale.Patterns.Negative)
var quoted = regexp.MustCompile(locale.Patterns.Quote)

type Match struct {
	domain.Marker
	index int
}

func Candidates(cues []domain.Cue, keywords string, ai bool) []Match {
	return matchCandidates(cues, keywords, ai, captions.MatchKey)
}

func matchCandidates(cues []domain.Cue, keywords string, ai bool, key func(string) string) []Match {
	terms := captions.KeywordKeys(keywords, key)
	var out []Match
	var next string
	for i, q := range cues {
		if i == 0 {
			next = key(q.Text)
		}
		text := next
		whole, joined := q.Text, text
		if i+1 < len(cues) {
			next = key(cues[i+1].Text)
			if cues[i+1].Start <= q.End+2 {
				whole += " " + cues[i+1].Text
				joined += next
			}
		}
		pos, last := len(text), 0
		find := func(loc []int) bool {
			if len(loc) < 2 || loc[0] < 0 || loc[0] >= len(text) {
				return false
			}
			pos = min(pos, loc[0])
			last = max(last, loc[1])
			return true
		}
		a, b := find(clip.FindStringIndex(joined)), find(mark.FindStringIndex(joined))
		for _, t := range terms {
			start := strings.Index(joined, t)
			find([]int{start, start + len(t)})
		}
		if pos == len(text) {
			continue
		}
		m := domain.Marker{At: q.Start, Type: "review", Text: q.Text}
		if last > len(text) {
			m.Text = whole
		}
		switch {
		case a && b:
			m.Type = "both"
		case a:
			m.Type = "clip"
		case b:
			m.Type = "mark"
		}
		if !ai {
			if neg.MatchString(key(m.Text)) {
				continue
			}
			if quoted.MatchString(m.Text) {
				m.Type = "review"
			}
		}
		var offset int
		for _, w := range q.Words {
			offset += len(key(w.Word))
			if !m.Precise && offset > pos {
				m.At = w.Start
				m.Precise = true
			}
		}
		if offset != len(text) {
			m.At = q.Start
			m.Precise = false
		}
		if len(out) > 0 {
			prev := &out[len(out)-1]
			if prev.index+1 == i && prev.Text == cues[prev.index].Text+" "+q.Text {
				if prev.Type != m.Type && prev.Type != "review" && m.Type != "review" {
					prev.Type = "both"
				}
				continue
			}
			if m.At-prev.At < 5 && captions.Normalize(m.Text) == captions.Normalize(prev.Text) {
				continue
			}
		}
		out = append(out, Match{m, i})
	}
	return out
}

func Preview(view *domain.Timeline, hits []Match, ai bool) {
	view.Markers = make([]domain.Marker, 0, len(hits))
	for _, h := range hits {
		h.Pending = ai
		view.Markers = append(view.Markers, h.Marker)
	}
	view.Candidates = len(hits)
}

func (j *Run) Keywords(ctx context.Context, cues []domain.Cue, source string, terms string) (string, error) {
	models := j.Selection
	var e error
	if e = j.Status(locale.Analysis.FindingCandidates, 72); e != nil {
		return "", e
	}
	hits := Candidates(cues, terms, models.AI)
	// Rescan across segment boundaries before classification.
	Preview(j.View, hits, models.AI)
	var blocks []scanBlock
	if models.AI && models.Discover {
		blocks = scanBlocks(cues)
		j.View.ScanTotal = len(blocks)
	}
	if e = j.SaveProgress(); e != nil {
		return "", e
	}
	pending := j.View.Markers
	out := []domain.Marker{}
	for n, h := range hits {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if models.AI {
			if e = j.Status(fmt.Sprintf(locale.Analysis.Classifying, n+1, len(hits)), 73+26*n/(len(hits)+len(blocks))); e != nil {
				return "", e
			}
			w := contextWindow(cues, h, models.Before, models.After)
			name := "ai:" + store.Signature([]any{prompt.Decision, j.Endpoint, models.LLM, h.Marker, w.Lines})
			var d decision
			if ok, err := store.Load(j.Dir, name, &d); err != nil {
				return "", err
			} else if !ok {
				d, err = judge(j, fmt.Sprintf(locale.Analysis.Command, n+1), func() (decision, error) { return classify(ctx, j.Backend, models.LLM, w.Lines, h.Text) })
				if err != nil {
					return "", err
				}
				if err = store.Save(j.Dir, name, d); err != nil {
					return "", err
				}
			}
			w.apply(&h.Marker, d)
		}
		if h.Type != "skip" {
			// Repeated instructions from the same utterance share one playback link.
			if n := len(out); n > 0 && h.Type != "review" && h.Type == out[n-1].Type && h.At >= out[n-1].At && h.At-out[n-1].At <= 2 {
				out[n-1].Text += " " + h.Text
				if out[n-1].Excerpt == nil && h.Excerpt != nil && h.Excerpt.Start <= out[n-1].At {
					out[n-1].Excerpt = h.Excerpt
					out[n-1].Summary = h.Summary
				}
			} else {
				out = append(out, h.Marker)
			}
		}
		if models.AI {
			j.View.Reviewed = n + 1
			j.View.Markers = append(out[:len(out):len(out)], pending[n+1:]...)
			if e = j.SaveProgress(); e != nil {
				return "", e
			}
		}
	}
	if models.AI {
		source += " · " + models.LLM
		if len(blocks) > 0 {
			out, e = j.discoverEvents(ctx, cues, blocks, out)
			if e != nil {
				return "", e
			}
			source = fmt.Sprintf(locale.Analysis.FullScan, source)
		}
	} else {
		source = fmt.Sprintf(locale.Analysis.Keywords, source)
		j.View.Markers = out
		if e = j.SaveProgress(); e != nil {
			return "", e
		}
	}
	j.View.Markers = out
	return source, nil
}
