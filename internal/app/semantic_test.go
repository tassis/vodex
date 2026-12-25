package app

import (
	"context"
	_ "embed"
	"os"
	"slices"
	"testing"

	"yt-marker/internal/domain"
	"yt-marker/internal/service/profile"
)

// Opt-in qwen4 evaluation. Use the same two prompts as the standard preset.
// No production jobs, stored transcript text or audio are needed.
//
//go:embed testdata/semantic.srt
var semanticCaptions string

//go:embed testdata/intent.srt
var intentCaptions string

func TestSemanticExtractionQwen4(t *testing.T) {
	dir := os.Getenv("YT_MARKER_OMLX_TEST_DIR")
	if dir == "" {
		t.Skip("requires an idle oMLX server")
	}
	s, e := open(t.TempDir())
	must(t, e)
	defer s.db.Close()
	s.useTestConfig(t, dir)
	p, err := profile.Factory()
	must(t, err)
	p.Highlights, p.Chapters = false, false
	p.Revision = 1
	_, e = s.create(context.Background(), "", "synthetic", "subs", semanticCaptions, &domain.Selection{Profile: &p, LLM: "qwen4", AI: true}, 0)
	must(t, e)
	expected := map[float64]string{10: p.Rules[0].Name, 76: p.Rules[0].Name, 120: p.Rules[1].Name}
	for range 2 {
		j, e := s.take(context.Background())
		must(t, e)
		e = j.process()
		s.cancel()
		must(t, e)
		if j.mode != "rejudge" {
			continue
		}
		for _, m := range j.view.Markers {
			t.Logf("%.0fs %v %s / %s", m.At, m.Tags, m.Text, m.Reason)
			if m.At == 160 {
				t.Log("ambiguous cue, inspect manually")
				continue
			}
			if !slices.Contains(m.Tags, expected[m.At]) {
				t.Errorf("unexpected extraction at %.0fs", m.At)
			}
			delete(expected, m.At)
		}
	}
	if len(expected) > 0 {
		t.Error("missed requests", expected)
	}
}

func TestIntentOnly(t *testing.T) {
	p, err := profile.Factory()
	must(t, err)
	p.Revision = 1
	if len(p.Rules) != 2 || !p.Full || p.Rules[1].Keywords != "" {
		t.Fatal("expected semantic defaults")
	}
	p.Rules = []domain.ExtractionRule{{Name: p.Rules[1].Name, Enabled: true, Before: 3, After: 2}}
	p.Highlights, p.Chapters = false, false
	must(t, p.Validate())
	if !p.Commands || !p.Full || p.Rules[0].Prompt != "" {
		t.Fatal("name-only rule should scan every block")
	}
	if dir := os.Getenv("YT_MARKER_OMLX_TEST_DIR"); dir != "" {
		s, e := open(t.TempDir())
		must(t, e)
		defer s.db.Close()
		s.useTestConfig(t, dir)
		// Include transcription errors observed in an archive along with distractors.
		_, e = s.create(context.Background(), "", "intent-only", "subs", intentCaptions, &domain.Selection{Profile: &p, LLM: "qwen4", AI: true}, 0)
		must(t, e)
		expected := map[float64]bool{10: true, 53: true, 109: true}
		for range 2 {
			j, e := s.take(context.Background())
			must(t, e)
			e = j.process()
			s.cancel()
			must(t, e)
			if j.mode != "rejudge" {
				continue
			}
			for _, m := range j.view.Markers {
				t.Logf("%.0fs %s / %s", m.At, m.Text, m.Reason)
				if !expected[m.At] {
					t.Error("unexpected event", m.At)
				}
				delete(expected, m.At)
			}
		}
		if len(expected) > 0 {
			t.Error("missing intent", expected)
		}
	}
}
