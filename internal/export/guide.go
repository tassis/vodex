// Package export renders portable files without HTTP or database access.
package export

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"slices"
	"sort"

	"yt-marker/assets"
	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/media"
)

var guidePage = template.Must(template.New("guide").Parse(assets.GuideHTML))

type guideEntry struct {
	Title, Summary, Reason, Quote, Category string
	Start, End, Focus                       string
	Play, Jump                              string
	Second                                  int
}

type guideSection struct {
	Key, Name string
	Entries   []guideEntry
}

type guideData struct {
	ID, Version            int64
	Title, Duration, Watch string
	Final, Partial         bool
	Sections               []guideSection
	Style                  template.CSS
	Script                 template.JS
	Policy                 string
}

func guideClock(second int) string {
	return fmt.Sprintf("%02d:%02d:%02d", second/3600, second/60%60, second%60)
}

func guideLink(vid string, second int) string {
	if !media.ValidVideoID(vid) {
		return ""
	}
	return fmt.Sprintf("https://youtu.be/%s?t=%d", vid, max(0, second))
}

func guideItem(m domain.Marker, vid string) guideEntry {
	start := max(0, int(m.At))
	end := ""
	if m.Excerpt != nil {
		start = max(0, int(m.Excerpt.Start))
		if int(m.Excerpt.End) > start {
			end = guideClock(int(m.Excerpt.End))
		}
	}
	item := guideEntry{Title: m.Title, Summary: m.Summary, Reason: m.Reason, Category: m.Category, Start: guideClock(start), End: end, Play: guideLink(vid, start), Second: start}
	if item.Title == "" {
		item.Title = m.Text
	} else if m.Type != "chapter" {
		item.Quote = m.Text
	}
	if item.Category == "" {
		item.Category = map[string]string{"clip": "Shorts", "both": locale.Guide.ClipAndMark, "mark": locale.Guide.Mark, "review": locale.Guide.Review}[m.Type]
	}
	if m.Type != "chapter" {
		item.Focus = guideClock(max(0, int(m.At)))
		item.Jump = guideLink(vid, int(m.At))
	}
	return item
}

func guideSections(view domain.Timeline, vid string, done bool, section, tag, filter string) []guideSection {
	groups := []guideSection{{Key: "chapter", Name: locale.Guide.Chapters}, {Key: "highlight", Name: locale.Guide.Highlights}, {Key: "commands", Name: locale.Guide.Rules}}
	var out []guideSection
	for _, g := range groups {
		if section != "" && section != g.Key {
			continue
		}
		if s := view.Sections[g.Key]; !done && (s == nil || s.State != "done") {
			continue
		}
		for _, m := range view.Markers {
			if m.Pending || m.Section() != g.Key {
				continue
			}
			if section == "commands" {
				if tag != "" && !slices.Contains(m.Tags, tag) {
					continue
				}
				if filter != "" && filter != "all" && m.Type != filter && !(m.Type == "both" && (filter == "clip" || filter == "mark")) {
					continue
				}
			}
			g.Entries = append(g.Entries, guideItem(m, vid))
		}
		if len(g.Entries) > 0 {
			sort.SliceStable(g.Entries, func(i, j int) bool { return g.Entries[i].Second < g.Entries[j].Second })
			out = append(out, g)
		}
	}
	return out
}

var ErrEmptyGuide = errors.New(locale.Guide.NoEvents)

type Document struct {
	Filename, Policy string
	Body             []byte
}

func RenderGuide(record domain.Guide, section, tag, filter string) (Document, error) {
	data := guideData{ID: record.ID, Version: record.Version, Title: record.Title, Final: record.Final, Partial: record.Partial}
	view, vid := record.View, record.Vid
	data.Sections = guideSections(view, vid, !data.Partial, section, tag, filter)
	if len(data.Sections) == 0 {
		return Document{}, ErrEmptyGuide
	}
	if view.Duration > 0 {
		data.Duration = guideClock(int(view.Duration))
	}
	data.Watch = guideLink(vid, 0)
	// The only executable content is the embedded static script. User supplied
	// values stay in escaped HTML text and are never interpolated into JS.
	data.Style = template.CSS(assets.GuideCSS)
	data.Script = template.JS(assets.GuideJS)
	digest := sha256.Sum256([]byte(assets.GuideJS))
	data.Policy = "default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-" + base64.StdEncoding.EncodeToString(digest[:]) + "'; base-uri 'none'; form-action 'none'"
	var b bytes.Buffer
	if err := guidePage.Execute(&b, data); err != nil {
		return Document{}, err
	}
	suffix := ""
	if section != "" {
		suffix = "-" + data.Sections[0].Key
	}
	return Document{Filename: fmt.Sprintf("yt-marker-A%d%s.html", data.ID, suffix), Policy: data.Policy + "; frame-ancestors 'none'", Body: b.Bytes()}, nil
}
