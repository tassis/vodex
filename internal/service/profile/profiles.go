// Package profile manages factory and user-defined analysis rules.
package profile

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/prompt"
	"vodex/internal/store"
)

type Manager struct {
	dir string
	mu  sync.Mutex
}

func New(root string) *Manager { return &Manager{dir: store.ProfilesDir(root)} }

const factoryID = 1

func Factory() (domain.Profile, error) {
	p := Standard()
	p.ID, p.Builtin, p.Full = factoryID, true, true
	rules, err := prompt.DefaultRules()
	if err != nil {
		return domain.Profile{}, err
	}
	p.Rules = rules
	for i := range p.Rules {
		r := &p.Rules[i]
		r.Before, r.After, r.Enabled = p.Before, p.After, p.Commands
	}
	return p, p.Validate()
}

func Standard() domain.Profile {
	return domain.Profile{Default: true, ProfileContent: domain.ProfileContent{
		Name: locale.Profile.DefaultName, Commands: true, Highlights: true, Chapters: true,
		Before: 3, After: 2, Detail: locale.Profile.Standard, Threshold: locale.Profile.Standard,
	}}
}

type entry struct {
	domain.Profile
	filename string
}

// Keep numeric API identifiers stable across edits and safe for JS numbers.
// Copying a document under another file name gives it its own identity.
func fileID(name string) int64 {
	digest := sha256.Sum256([]byte(name))
	return int64(binary.BigEndian.Uint64(digest[:])>>12) + 2
}

func (m *Manager) read(name string, chosen bool) (entry, error) {
	data, err := os.ReadFile(filepath.Join(m.dir, name))
	if err != nil {
		return entry{}, err
	}
	p := domain.Profile{ID: fileID(name), Default: chosen}
	if err = json.Unmarshal(data, &p.ProfileContent); err != nil {
		return entry{}, err
	}
	if err = p.Validate(); err != nil {
		return entry{}, err
	}
	// This precondition only travels between the editor and the server.
	p.ETag = fmt.Sprintf("%x-%t", sha256.Sum256(data), chosen)
	return entry{p, name}, nil
}

func (m *Manager) list(ctx context.Context) ([]entry, error) {
	factory, err := Factory()
	if err != nil {
		return nil, err
	}
	items := []entry{{Profile: factory}}
	choice, err := os.ReadFile(filepath.Join(m.dir, "default"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	selected := strings.TrimRight(string(choice), "\r\n")
	// A broken custom default must not silently change automated analysis.
	items[0].Default = selected == ""
	files, err := os.ReadDir(m.dir)
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		name := file.Name()
		if !file.Type().IsRegular() || !strings.HasSuffix(name, ".json") {
			continue
		}
		item, err := m.read(name, name == selected)
		if err != nil {
			log.Printf("Skipping profile %q: %v", name, err)
			continue
		}
		if item.Default {
			items = append([]entry{item}, items...)
		} else {
			items = append(items, item)
		}
	}
	return items, nil
}

func (m *Manager) Profiles(ctx context.Context) ([]domain.Profile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items, err := m.list(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Profile, len(items))
	for i, item := range items {
		result[i] = item.Profile
	}
	return result, nil
}

func (m *Manager) find(ctx context.Context, id int64) (entry, error) {
	items, err := m.list(ctx)
	if err != nil {
		return entry{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	return entry{}, errors.New(locale.Profile.Missing)
}

func (m *Manager) choose(name string) error {
	path := filepath.Join(m.dir, "default")
	if name == "" {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return store.WriteProfileFile(path, []byte(name+"\n"), true)
}

func (m *Manager) SaveProfile(ctx context.Context, p domain.Profile) (int64, error) {
	if err := p.Validate(); err != nil {
		return 0, err
	}
	data, err := store.ProfileJSON(p.ProfileContent)
	if err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	name := store.ProfileFilename(p.Name)
	if p.ID != 0 {
		current, err := m.find(ctx, p.ID)
		if err != nil {
			return 0, err
		}
		if current.Builtin || current.ETag != p.ETag {
			return 0, errors.New(locale.Profile.ReadOnly)
		}
		name = current.filename
		if err = store.WriteProfileFile(filepath.Join(m.dir, name), data, true); err != nil {
			return 0, err
		}
		if current.Default {
			return p.ID, nil
		}
	} else {
		stem := strings.TrimSuffix(name, ".json")
		for i := 2; ; i++ {
			err = store.WriteProfileFile(filepath.Join(m.dir, name), data, false)
			if !errors.Is(err, os.ErrExist) {
				break
			}
			name = fmt.Sprintf("%s-%d.json", stem, i)
		}
		if err != nil {
			return 0, err
		}
	}
	if p.Default {
		if err = m.choose(name); err != nil {
			return 0, err
		}
	}
	return fileID(name), nil
}

func (m *Manager) DeleteProfile(ctx context.Context, id int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, err := m.find(ctx, id)
	if err != nil {
		return false, err
	}
	if item.Builtin || item.Default {
		return false, errors.New(locale.Profile.CannotDelete)
	}
	err = os.Remove(filepath.Join(m.dir, item.filename))
	return err == nil, err
}

func (m *Manager) ChooseProfile(ctx context.Context, id int64) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, err := m.find(ctx, id)
	if err != nil {
		return 0, err
	}
	return id, m.choose(item.filename)
}
