package store

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"vodex/assets/locale"
	"vodex/internal/domain"
)

// Completed transcripts are immutable. Publication always renames a complete
// file before the transaction exposes its fingerprint to dependent jobs.
type Files string

var digest = regexp.MustCompile("^[0-9a-f]{64}$")

func (f Files) transcript(id string) (string, error) {
	if !digest.MatchString(id) {
		return "", errors.New(locale.Job.InvalidTranscriptID)
	}
	return filepath.Join(string(f), "transcripts", id+".json.gz"), nil
}

func (f Files) Publish(id string, cues []domain.Cue) error {
	path, err := f.transcript(id)
	if err != nil {
		return err
	}
	// A previously published file can already be in use by other versions.
	if _, err = os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return write(path, cues)
}

func (f Files) Read(id string) ([]domain.Cue, error) {
	path, err := f.transcript(id)
	if err != nil {
		return nil, err
	}
	var cues []domain.Cue
	if err = read(path, &cues); err != nil {
		return nil, fmt.Errorf(locale.Job.ReadTranscript, err)
	}
	return cues, nil
}

func (f Files) Delete(id string) error {
	path, err := f.transcript(id)
	if err != nil {
		return err
	}
	for _, name := range []string{path, filepath.Join(string(f), "audio-events", id+".json.gz")} {
		if err = os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Checkpoints exist only for unfinished work. Callers supply internal unit
// IDs (never titles, URLs, or prompts) and a job-specific working directory.
func Save(dir, unit string, value any) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return write(filepath.Join(dir, unit+".json.gz"), value)
}

func Load(dir, unit string, out any) (bool, error) {
	err := read(filepath.Join(dir, unit+".json.gz"), out)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func write(path string, value any) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	w, _ := gzip.NewWriterLevel(tmp, gzip.BestSpeed)
	err = json.NewEncoder(w).Encode(value)
	err = errors.Join(err, w.Close())
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func read(path string, out any) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	r, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer r.Close()
	// Read through EOF to verify the gzip checksum.
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}
