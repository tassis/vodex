package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"vodex/internal/domain"
)

func ProfilesDir(root string) string { return filepath.Join(root, "profiles") }

var unsafeName = regexp.MustCompile(`[^\pL\pN_-]+`)

func ProfileFilename(name string) string {
	stem := strings.Trim(unsafeName.ReplaceAllString(name, "-"), "-")
	if stem == "" {
		stem = "profile"
	}
	return stem + ".json"
}

func ProfileJSON(p domain.ProfileContent) ([]byte, error) {
	data, err := json.MarshalIndent(p, "", "  ")
	return append(data, '\n'), err
}

// Publish a complete file. Creates and migrations must never replace a
// document copied into the directory by an operator.
func WriteProfileFile(path string, data []byte, replace bool) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".profile-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	return os.Link(f.Name(), path)
}

// Migration 3 runs inside Goose's SQLite transaction. An interrupted
// migration can reuse identical files but cannot overwrite local edits.
func migrateProfiles(dir string) func(context.Context, *sql.Tx) error {
	return func(ctx context.Context, tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT id,chosen,data FROM analysis_profiles WHERE builtin=0 ORDER BY id")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var chosen bool
			var raw []byte
			if err = rows.Scan(&id, &chosen, &raw); err != nil {
				return err
			}
			var p domain.Profile
			if err = json.Unmarshal(raw, &p.ProfileContent); err != nil {
				return fmt.Errorf("profile %d: %w", id, err)
			}
			if err = p.Validate(); err != nil {
				return fmt.Errorf("profile %d: %w", id, err)
			}
			data, err := ProfileJSON(p.ProfileContent)
			if err != nil {
				return err
			}
			name := fmt.Sprintf("%d-%s", id, ProfileFilename(p.Name))
			if err = publishMigration(filepath.Join(dir, name), data); err != nil {
				return err
			}
			if chosen {
				if err = publishMigration(filepath.Join(dir, "default"), []byte(name+"\n")); err != nil {
					return err
				}
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		d, err := os.Open(dir)
		if err != nil {
			return err
		}
		if err = errors.Join(d.Sync(), d.Close()); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DROP TABLE analysis_profiles")
		return err
	}
}

func publishMigration(path string, data []byte) error {
	err := WriteProfileFile(path, data, false)
	if !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode().IsRegular() {
		existing, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Equal(existing, data) {
			return nil
		}
	}
	return fmt.Errorf("profile migration conflict at %s: move the existing file aside and restart", path)
}
