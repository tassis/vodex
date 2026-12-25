package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/prompt"
	"yt-marker/internal/provider"
	"yt-marker/internal/service/captions"
	"yt-marker/internal/store"
)

// Each cue belongs to one core. Only the evidence around a core overlaps.
type scanBlock struct{ lo, first, end, hi int }

func scanBlocks(c []domain.Cue) []scanBlock {
	return scanBlocksFor(c, 300)
}

func scanBlocksFor(c []domain.Cue, seconds int) []scanBlock {
	var blocks []scanBlock
	for i := 0; i < len(c); {
		boundary := float64((int(c[i].Start)/seconds + 1) * seconds)
		end, chars := i, 0
		for end < len(c) && c[end].Start < boundary && end-i < 200 {
			n := utf8.RuneCountInString(c[end].Text)
			if end > i && chars+n > 5000 {
				break
			}
			chars += n
			end++
		}
		lo, hi := i, end
		for lo > 0 && i-lo < 24 && c[lo-1].End >= c[i].Start-30 {
			lo--
		}
		for hi < len(c) && hi-end < 24 && c[hi].Start <= c[end-1].End+30 {
			hi++
		}
		blocks = append(blocks, scanBlock{lo, i, end, hi})
		i = end
	}
	return blocks
}

func (b scanBlock) message(c []domain.Cue, previous string) []byte {
	return b.messageWithTiming(c, previous, false)
}

func (b scanBlock) messageWithTiming(c []domain.Cue, previous string, timed bool) []byte {
	lines := make([][2]any, 0, b.hi-b.lo)
	for i, q := range c[b.lo:b.hi] {
		lines = append(lines, [2]any{i + 1, q.Text})
	}
	source := map[string]any{"first": b.first - b.lo + 1, "last": b.end - b.lo, "previous": previous, "lines": lines}
	if timed {
		// Keep line IDs stable while making pauses visible in sparse transcripts.
		offsets := make([]int, b.hi-b.lo)
		for i, row := range c[b.lo:b.hi] {
			offsets[i] = int(row.Start - c[b.lo].Start)
		}
		source["offsets"] = offsets
	}
	msg, _ := json.Marshal(source)
	return msg
}

type findings struct {
	Highlights []prompt.Finding `json:"highlights"`
	Chapters   []prompt.Finding `json:"chapters"`
}

func decodeFindings(raw string) (findings, error) {
	if _, tail, ok := strings.Cut(raw, "</think>"); ok {
		raw = tail
	}
	start, end := strings.IndexByte(raw, '{'), strings.LastIndexByte(raw, '}')
	var f findings
	if start < 0 || end <= start || json.Unmarshal([]byte(raw[start:end+1]), &f) != nil || f.Highlights == nil || f.Chapters == nil {
		return findings{}, errors.New(locale.Analysis.IncompleteDiscovery)
	}
	return f, nil
}

func (b scanBlock) resolve(c []domain.Cue, f findings) ([]domain.Marker, error) {
	var result []domain.Marker
	first, last := b.first-b.lo+1, b.end-b.lo
	rows := c[b.lo:b.hi]
	invalid := errors.New(locale.Analysis.InvalidEvent)
	add := func(x prompt.Finding, typ string) error {
		if typ == "chapter" {
			x.Focus = x.From
			x.To = x.From
		}
		if x.From < 1 || x.To > len(rows) || x.From > x.Focus || x.Focus > x.To || strings.TrimSpace(x.Title) == "" || strings.TrimSpace(x.Summary) == "" {
			return invalid
		}
		if x.Focus < first || x.Focus > last {
			return nil
		}
		q, a, z := rows[x.Focus-1], rows[x.From-1], rows[x.To-1]
		if z.End < a.Start {
			return invalid
		}
		result = append(result, domain.Marker{Reason: strings.TrimSpace(x.Reason), Title: strings.TrimSpace(x.Title), Summary: strings.TrimSpace(x.Summary), Type: typ, At: q.Start, Text: q.Text, Excerpt: &domain.Excerpt{Start: a.Start, End: z.End}})
		return nil
	}
	for _, x := range f.Highlights {
		if err := add(x, "highlight"); err != nil {
			return nil, err
		}
	}
	if f.Chapters != nil && b.first == 0 && (len(f.Chapters) == 0 || f.Chapters[0].From != first) {
		return nil, errors.New(locale.Analysis.MissingFirstChapter)
	}
	for _, x := range f.Chapters {
		if err := add(x, "chapter"); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].At < result[j].At })
	return result, nil
}

func (j *Run) scanPart(ctx context.Context, c []domain.Cue, b scanBlock, previous string) ([]domain.Marker, error) {
	msg := b.message(c, previous)
	key := "scan:" + store.Signature([]any{prompt.Scan, j.Endpoint, j.Selection.LLM, json.RawMessage(msg)})
	var f findings
	if ok, e := store.Load(j.Dir, key, &f); e != nil {
		return nil, e
	} else if ok {
		return b.resolve(c, f)
	}
	instruction := prompt.Scan
	var problem error
	return judge(j, fmt.Sprintf(locale.Analysis.Block, j.View.Scanned+1), func() ([]domain.Marker, error) {
		raw, e := j.Backend.Chat(ctx, j.Selection.LLM, instruction, msg, 1400)
		if e != nil {
			return nil, e
		}
		f, problem = decodeFindings(raw)
		if problem == nil {
			var list []domain.Marker
			list, problem = b.resolve(c, f)
			if problem == nil {
				return list, store.Save(j.Dir, key, f)
			}
		}
		instruction = prompt.RetryScan(problem)
		return nil, provider.Retryable(problem)
	})
}

func (j *Run) discoverEvents(ctx context.Context, c []domain.Cue, blocks []scanBlock, commands []domain.Marker) ([]domain.Marker, error) {
	var chapters, highlights []domain.Marker
	var previous string
	var result []domain.Marker
	for i, b := range blocks {
		if err := j.Status(fmt.Sprintf(locale.Analysis.Scanning, i+1, len(blocks)), 73+26*(i+j.View.Candidates)/(len(blocks)+j.View.Candidates)); err != nil {
			return nil, err
		}
		list, err := j.scanPart(ctx, c, b, previous)
		if err != nil {
			return nil, fmt.Errorf(locale.Analysis.ScanFailed, i+1, err)
		}
		for _, m := range list {
			if m.Type == "chapter" {
				if n := len(chapters); n > 0 {
					last := chapters[n-1]
					if last.At >= m.At || captions.Normalize(last.Title) == captions.Normalize(m.Title) {
						continue
					}
					last.Excerpt.End = m.At
				} else {
					m.Excerpt.Start = 0
				}
				chapters = append(chapters, m)
				previous = m.Title + " — " + m.Summary
			} else {
				if n := len(highlights); n > 0 {
					last := highlights[n-1]
					if last.At == m.At || (last.Excerpt.End >= m.At && m.Excerpt.Start <= last.At) {
						last.Excerpt.Start = min(last.Excerpt.Start, m.Excerpt.Start)
						last.Excerpt.End = max(last.Excerpt.End, m.Excerpt.End)
						continue
					}
				}
				highlights = append(highlights, m)
			}
		}
		if n := len(chapters); n > 0 {
			end := c[b.end-1].End
			if i == len(blocks)-1 {
				end = j.View.Duration
			}
			chapters[n-1].Excerpt.End = end
		}
		result = append([]domain.Marker{}, commands...)
		result = append(result, highlights...)
		result = append(result, chapters...)
		sort.SliceStable(result, func(i, j int) bool { return result[i].At < result[j].At })
		j.View.Scanned = i + 1
		j.View.Markers = result
		if err = j.SaveProgress(); err != nil {
			return nil, err
		}
	}
	return result, nil
}
