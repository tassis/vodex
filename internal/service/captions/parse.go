package captions

import (
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"yt-marker/internal/domain"
)

var stamp = regexp.MustCompile(`(?m)^((?:\d+:)?\d\d:\d\d[.,]\d{3})\s+-->\s+((?:\d+:)?\d\d:\d\d[.,]\d{3}).*$`)
var blank = regexp.MustCompile(`\n\s*\n`)
var tag = regexp.MustCompile(`<[^>]+>`)

func seconds(t string) float64 {
	var n float64
	for _, part := range strings.Split(strings.ReplaceAll(t, ",", "."), ":") {
		v, _ := strconv.ParseFloat(part, 64)
		n = n*60 + v
	}
	return n
}

func Parse(raw string) []domain.Cue {
	var out []domain.Cue
	prev := ""
	for _, block := range blank.Split(strings.ReplaceAll(raw, "\r", ""), -1) {
		m := stamp.FindStringSubmatch(block)
		if m == nil {
			continue
		}
		start, end := seconds(m[1]), seconds(m[2])
		_, body, _ := strings.Cut(block, m[0])
		line := strings.TrimSpace(html.UnescapeString(tag.ReplaceAllString(body, "")))
		if end <= start || line == "" {
			continue
		}
		parts := strings.Split(line, "\n")
		if len(out) > 0 && start <= out[len(out)-1].End+.2 && parts[0] == prev {
			parts = parts[1:]
		}
		if len(parts) > 0 {
			prev = parts[len(parts)-1]
			out = append(out, domain.Cue{Start: start, End: end, Text: strings.Join(parts, " ")})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Start < out[b].Start })
	return out
}
