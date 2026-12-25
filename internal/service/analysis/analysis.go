package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/prompt"
	"yt-marker/internal/provider"
	"yt-marker/internal/service/captions"
)

var sectionNames = map[string]string{"chapter": locale.Analysis.Chapters, "commands": locale.Guide.Rules, "highlight": locale.Guide.Highlights}

// A nonzero through is an open live stream with a released prefix. A
// published stream uses the very same block plan, now including the tail.
func (j *Run) Profile(ctx context.Context, c []domain.Cue, through float64, old domain.Timeline) error {
	models := j.Selection
	p := models.Profile
	var blocks []scanBlock
	if models.LiveMinutes > 0 {

		blocks = liveBlocks(c, models.LiveMinutes, through)
	} else {
		blocks = scanBlocks(c)
	}
	var hits []Match
	var units []ruleUnit
	// Prior engines cache by unit index. Keep their original block selection
	// on resume, or a cached decision could land on a different block.
	key := captions.MatchKey
	if models.Engine == 1 || models.Engine == 2 {
		key = captions.Normalize
	}
	if p.Commands && p.Rules != nil {
		units = ruleUnits(c, blocks, p.Rules, key)
	}
	if p.Commands && !p.Full {
		hits = matchCandidates(c, p.Keywords, models.AI, key)
		if through > 0 {
			hits = hits[:sort.Search(len(hits), func(i int) bool { return c[hits[i].index].Start >= through })]
		}
	}
	j.View.Sections = map[string]*domain.SectionState{}
	j.View.Markers = []domain.Marker{}
	j.View.LiveThrough = old.LiveThrough
	for _, key := range []string{"chapter", "commands", "highlight"} {
		if !(key == "chapter" && p.Chapters || key == "highlight" && p.Highlights || key == "commands" && p.Commands) {
			continue
		}
		size := len(blocks)
		if key == "commands" && p.Rules != nil {
			size = len(units)
		}
		if key == "commands" && !p.Full {
			size = len(hits)
			j.View.Candidates = size
		} else {
			j.View.ScanTotal += size
		}
		sec := &domain.SectionState{State: "queued", Total: size}
		if prior := old.Sections[key]; prior != nil {
			if prior.Ready > size {
				return errors.New(locale.Analysis.LiveProgressMismatch)
			}
			sec.Ready = prior.Ready
			if prior.State == "done" && prior.Total == size {
				sec = prior
			}
			for _, m := range old.Markers {
				if m.Section() == key {
					j.View.Markers = append(j.View.Markers, m)
				}
			}
		}
		j.View.Sections[key] = sec
	}
	if models.LiveMinutes > 0 {
		// Extend the open chapter even if the next block has no topic change.
		for i := len(j.View.Markers) - 1; i >= 0; i-- {
			m := &j.View.Markers[i]
			if m.Type == "chapter" && m.Excerpt != nil {
				m.Excerpt.End = j.View.Duration
				break
			}
		}
	}
	var failures []string
	for _, key := range []string{"chapter", "commands", "highlight"} {
		sec := j.View.Sections[key]
		if sec == nil || sec.State == "done" {
			continue
		}
		sec.State = "running"
		if e := j.sectionProgress(p); e != nil {
			return e
		}
		for i := sec.Ready; i < sec.Total; i++ {
			if e := ctx.Err(); e != nil {
				return e
			}
			step := fmt.Sprintf("%s %d / %d", sectionNames[key], i+1, sec.Total)
			total := max(1, j.View.Candidates+j.View.ScanTotal)
			if e := j.Status(step, 99*(j.View.Scanned+j.View.Reviewed)/total); e != nil {
				return e
			}
			// The section cursor and its events commit together, including partial passes.
			var list []domain.Marker
			var e error
			if key == "commands" && p.Rules != nil {
				list, e = units[i].analyze(ctx, j, c, step, models.Engine)
			} else {
				list, e = j.analyzeUnit(ctx, c, blocks, hits, p, key, i, step, models.Engine)
			}
			if e != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				sec.State = "failed"
				sec.Error = step + " · " + e.Error()
				failures = append(failures, sec.Error)
				break
			}
			j.mergeUnit(list, key)
			sec.Ready++
			if e := j.sectionProgress(p); e != nil {
				return e
			}
		}
		if sec.State != "failed" {
			sec.State = "done"
			if through > 0 {
				sec.State = "waiting"
			}
		}
		if e := j.sectionProgress(p); e != nil {
			return e
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, " / "))
	}
	if models.LiveMinutes > 0 {
		j.View.LiveThrough = j.View.Duration
		if through > 0 {
			j.View.LiveThrough = through
		}
		if e := j.sectionProgress(p); e != nil {
			return e
		}
	}
	return nil
}

func (j *Run) sectionProgress(p *domain.Profile) error {
	j.View.Scanned = 0
	for key, s := range j.View.Sections {
		if key == "commands" && !p.Full {
			j.View.Reviewed = s.Ready
		} else {
			j.View.Scanned += s.Ready
		}
	}
	sort.SliceStable(j.View.Markers, func(i, k int) bool { return j.View.Markers[i].At < j.View.Markers[k].At })
	return j.SaveProgress()
}

func (j *Run) mergeUnit(list []domain.Marker, key string) {
	for _, m := range list {
		if m.Type == "rule" {
			merged := false
			for i := range j.View.Markers {
				prior := &j.View.Markers[i]
				if prior.Type == "rule" && prior.At == m.At && prior.Text == m.Text {
					for _, name := range m.Tags {
						prior.AddTag(name)
					}
					if m.Reason != "" && m.Reason != prior.Reason {
						prior.Reason = strings.TrimSpace(prior.Reason + " " + m.Reason)
					}
					merged = true
					break
				}
			}
			if !merged {
				j.View.Markers = append(j.View.Markers, m)
			}
			continue
		}
		var prev *domain.Marker
		for k := len(j.View.Markers) - 1; k >= 0; k-- {
			if j.View.Markers[k].Section() == key {
				prev = &j.View.Markers[k]
				break
			}
		}
		if key == "chapter" {
			if prev == nil {
				m.Excerpt.Start = 0
			} else {
				if prev.At >= m.At || captions.Normalize(prev.Title) == captions.Normalize(m.Title) {
					continue
				}
				prev.Excerpt.End = m.At
			}
			m.Excerpt.End = max(j.View.Duration, m.At)
		} else if prev != nil && prev.Type == m.Type {
			if prev.At == m.At {
				continue
			}
			if key == "highlight" && prev.Excerpt.End >= m.At && m.Excerpt.Start <= prev.At {
				prev.Excerpt.End = max(prev.Excerpt.End, m.Excerpt.End)
				continue
			}
			if key == "commands" && m.At-prev.At <= 2 && prev.Category == m.Category && captions.Normalize(prev.Text) == captions.Normalize(m.Text) {
				continue
			}
		}
		j.View.Markers = append(j.View.Markers, m)
	}
}

func (j *Run) chapterHint(at float64) string {
	var hint string
	for _, m := range j.View.Markers {
		if m.Type == "chapter" && m.At <= at {
			hint = m.Title + " — " + m.Summary
		}
	}
	return hint
}

func (j *Run) analyzeUnit(ctx context.Context, c []domain.Cue, blocks []scanBlock, hits []Match, p *domain.Profile, key string, i int, step string, engine int) ([]domain.Marker, error) {
	var msg []byte
	var decode func(string) ([]domain.Marker, error)
	if key == "commands" && !p.Full {
		h := hits[i]
		w := contextWindow(c, h, p.Before, p.After)
		msg, _ = json.Marshal(map[string]any{"context": w.Lines, "match": h.Text, "chapter": j.chapterHint(h.At)})

		decode = func(raw string) ([]domain.Marker, error) {
			d, ok := decodeDecision(raw)
			if !ok {
				return nil, errors.New(locale.Analysis.InvalidCommand)
			}
			if d.Type == "skip" {
				return nil, nil
			}
			m := h.Marker
			w.apply(&m, d)
			return []domain.Marker{m}, nil
		}
	} else {
		b := blocks[i]
		if key == "commands" {
			for b.lo > 0 && c[b.lo-1].End >= c[b.first].Start-float64(p.Before*60) {
				b.lo--
			}
			for b.hi < len(c) && c[b.hi].Start <= c[b.end-1].End+float64(p.After*60) {
				b.hi++
			}
		}
		msg = b.message(c, j.chapterHint(c[b.first].Start))
		decode = func(raw string) ([]domain.Marker, error) { return b.decodeUnit(c, key, raw) }
	}
	original := prompt.Unit(p, key, engine, j.Selection.LiveMinutes)
	instruction := original

	return judge(j, step, func() ([]domain.Marker, error) {
		raw, e := j.Backend.Chat(ctx, j.Selection.LLM, prompt.Final(instruction), msg, 2200)
		if e != nil {
			return nil, e
		}
		list, e := decode(raw)
		if e != nil {
			instruction = prompt.RetryUnit(original, e)
			return nil, provider.Retryable(e)
		}
		return list, nil
	})
}

// A single-pass request has exactly one expected list. Some models return
// that list directly, including a fenced [] when nothing matched. Never
// infer an empty list from missing, null or malformed output.
func modelList[T any](raw, field string) ([]T, error) {
	if _, tail, ok := strings.Cut(raw, "</think>"); ok {
		raw = tail
	}
	raw = strings.TrimSpace(raw)
	if body, fenced := strings.CutPrefix(raw, "```"); fenced {
		body, closed := strings.CutSuffix(body, "```")
		if !closed {
			return nil, errors.New(locale.Analysis.IncompleteFence)
		}
		body = strings.TrimSpace(body)
		if len(body) >= 4 && strings.EqualFold(body[:4], "json") {
			body = strings.TrimSpace(body[4:])
		}
		raw = body
	}
	data := json.RawMessage(raw)
	if !strings.HasPrefix(raw, "[") {
		var obj map[string]json.RawMessage
		if err := prompt.DecodeObject(raw, &obj); err != nil {
			return nil, fmt.Errorf(locale.Analysis.ExpectedObject, field)
		}
		data = obj[field]
		if data == nil {
			for k, value := range obj {
				if strings.EqualFold(k, field) {
					data = value
					break
				}
			}
		}
	}
	var items []T
	if len(data) == 0 || string(data) == "null" {
		return nil, fmt.Errorf(locale.Analysis.MissingArray, field, field)
	}
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf(locale.Analysis.InvalidArray, field)
	}
	return items, nil
}

func (b scanBlock) decodeUnit(c []domain.Cue, key, raw string) ([]domain.Marker, error) {
	switch key {
	case "chapter":
		items, err := modelList[prompt.Finding](raw, "chapters")
		if err != nil {
			return nil, err
		}
		return b.resolve(c, findings{Chapters: items})
	case "highlight":
		items, err := modelList[prompt.Finding](raw, "highlights")
		if err != nil {
			return nil, err
		}
		return b.resolve(c, findings{Highlights: items})
	case "commands":
	default:
		return nil, errors.New(locale.Analysis.UnknownType)
	}
	type command struct {
		decision
		Focus int `json:"focus"`
	}
	commands, err := modelList[command](raw, "commands")
	if err != nil {
		return nil, err
	}
	rows := c[b.lo:b.hi]
	var list []domain.Marker
	for i, d := range commands {
		if d.Focus < b.first-b.lo+1 || d.Focus > b.end-b.lo || d.From < 1 || d.From > d.Focus || d.To < d.From || d.To > len(rows) {
			return nil, fmt.Errorf(locale.Analysis.InvalidCommandRange, i+1, d.From, d.Focus, d.To, len(rows))
		}
		switch d.Type {
		case "clip", "mark", "review", "both":
		default:
			return nil, fmt.Errorf(locale.Analysis.InvalidCommandType, i+1)
		}
		target := rows[d.Focus-1]
		m := domain.Marker{At: target.Start, Text: target.Text}
		w := window{Target: d.Focus, Cues: rows}
		w.apply(&m, d.decision)
		list = append(list, m)
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].At < list[j].At })
	return list, nil
}
