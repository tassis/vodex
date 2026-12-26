package analysis

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/prompt"
	"vodex/internal/provider"
	"vodex/internal/service/captions"
)

type ruleUnit struct {
	block scanBlock
	rules []domain.ExtractionRule
}

func ruleUnits(c []domain.Cue, blocks []scanBlock, rules []domain.ExtractionRule, key func(string) string) []ruleUnit {
	filters := make([][]string, len(rules))
	needText := false
	for i, r := range rules {
		if r.Enabled && r.Keywords != "" {
			filters[i] = captions.KeywordKeys(r.Keywords, key)
			needText = true
		}
	}
	var units []ruleUnit
	for _, b := range blocks {
		var text strings.Builder
		if needText {
			for _, q := range c[b.first:b.end] {
				text.WriteString(key(q.Text))
			}
		}
		var batch []domain.ExtractionRule
		for i, r := range rules {
			if !r.Enabled {
				continue
			}
			if r.Keywords != "" {
				found := false
				for _, t := range filters[i] {
					if strings.Contains(text.String(), t) {
						found = true
						break
					}
				}
				if !found {
					continue
				}
			}
			batch = append(batch, r)
			if len(batch) == 6 {
				units = append(units, ruleUnit{b, batch})
				batch = nil
			}
		}
		if len(batch) > 0 {
			units = append(units, ruleUnit{b, batch})
		}
	}
	return units
}

func (u ruleUnit) analyze(ctx context.Context, j *Run, c []domain.Cue, step string, engine int) ([]domain.Marker, error) {
	b := u.block
	for _, r := range u.rules {
		for b.lo > 0 && c[b.lo-1].End >= c[b.first].Start-float64(r.Before*60) {
			b.lo--
		}
		for b.hi < len(c) && c[b.hi].Start <= c[b.end-1].End+float64(r.After*60) {
			b.hi++
		}
	}

	msg := b.messageWithTiming(c, j.chapterHint(c[b.first].Start), engine >= 4)
	original := prompt.Rules(u.rules, j.Selection.Profile.SharedPrompt, engine, j.Selection.LiveMinutes)
	instruction := original
	return judge(j, step, func() ([]domain.Marker, error) {
		raw, e := j.Backend.Chat(ctx, j.Selection.LLM, prompt.Final(instruction), msg, 3000)
		if e != nil {
			return nil, e
		}
		out, e := u.decode(c, b, raw)
		if e != nil {
			instruction = prompt.RetryRules(original, e, b.first-b.lo+1, b.end-b.lo)
			return nil, provider.Retryable(e)
		}
		return out, nil
	})
}

func (u ruleUnit) decode(c []domain.Cue, b scanBlock, raw string) ([]domain.Marker, error) {
	type event struct {
		prompt.Finding
		Tags []string `json:"tags"`
	}
	events, err := modelList[event](raw, "events")
	if err != nil {
		return nil, err
	}
	allowed := map[string]domain.ExtractionRule{}
	for _, r := range u.rules {
		allowed[r.Name] = r
	}
	rows := c[b.lo:b.hi]
	var out []domain.Marker
	first, last := b.first-b.lo+1, b.end-b.lo
	for i, d := range events {
		if d.Focus < 1 || d.Focus > len(rows) {
			return nil, fmt.Errorf(locale.Analysis.InvalidFocus, i+1, d.Focus, len(rows))
		}
		// The same line can occur in several overlapping inputs. Only its
		// owning block may emit it. The excerpt itself can cross boundaries.
		if d.Focus < first || d.Focus > last {
			continue
		}
		if len(d.Tags) == 0 {
			return nil, fmt.Errorf(locale.Analysis.MissingTags, i+1)
		}
		if strings.TrimSpace(d.Summary) == "" {
			return nil, fmt.Errorf(locale.Analysis.MissingSummary, i+1)
		}
		if d.From < 1 || d.From > d.Focus || d.To < d.From || d.To > len(rows) {
			return nil, fmt.Errorf(locale.Analysis.InvalidRange, i+1, d.From, d.Focus, d.To, len(rows))
		}
		q := rows[d.Focus-1]
		a, z := rows[d.From-1].Start, rows[d.To-1].End
		m := domain.Marker{Type: "rule", At: q.Start, Text: q.Text, Title: d.Title, Summary: d.Summary, Reason: d.Reason}
		before, after := 0, 0
		for _, name := range d.Tags {
			r, ok := allowed[name]
			if !ok {
				return nil, fmt.Errorf(locale.Analysis.UnknownTag, i+1)
			}
			before = max(before, r.Before)
			after = max(after, r.After)
			m.AddTag(name)
		}
		a = max(a, q.Start-float64(60*before))
		z = min(z, q.End+float64(60*after))
		if z <= a {
			return nil, fmt.Errorf(locale.Analysis.EmptyRange, i+1)
		}
		m.Excerpt = &domain.Excerpt{Start: a, End: z}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, k int) bool { return out[i].At < out[k].At })
	return out, nil
}
