package sound

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSamples(t *testing.T) {
	dir := os.Getenv("VODEX_SOUND_SAMPLES")
	if dir == "" {
		t.Skip("set VODEX_SOUND_SAMPLES to a directory of 16 kHz mono PCM16 .pcm files")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.pcm"))
	if err != nil || len(files) == 0 {
		t.Fatal("missing samples", err)
	}
	for _, file := range files {
		pcm, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		events, err := Detect(t.Context(), pcm)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(filepath.Base(file), events)
		if strings.HasPrefix(filepath.Base(file), "laughter-") && (len(events) == 0 || events[0].Kind != "laughter") {
			t.Error("missed laughter", file)
		}
	}
}
