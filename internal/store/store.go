// Package store owns the on-disk layout. No old database or recording directory is scanned.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"

	"vodex/assets/locale"
	"vodex/internal/store/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Open(dir string) (*sql.DB, error) {
	// A partial restore must never trigger garbage collection against a blank database.
	_, err := os.Stat(filepath.Join(dir, "marker.sqlite"))
	fresh := errors.Is(err, os.ErrNotExist)
	if err != nil && !fresh {
		return nil, err
	}
	for _, name := range []string{"work", "recordings", "transcripts", "audio-events"} {
		if fresh {
			entries, err := os.ReadDir(filepath.Join(dir, name))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			if len(entries) > 0 {
				return nil, errors.New("marker.sqlite is missing from a nonempty data directory, restore the matching database backup or use an empty directory")
			}
		}
		if err := os.MkdirAll(filepath.Join(dir, name), 0700); err != nil {
			return nil, err
		}
	}
	path, err := filepath.Abs(filepath.Join(dir, "marker.sqlite"))
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: path}
	conn, err := sql.Open("sqlite", dsn.String()+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	if err = initialize(conn, dir); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func initialize(conn *sql.DB, dir string) error {
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	profiles := ProfilesDir(dir)
	if err := os.MkdirAll(profiles, 0700); err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, files,
		goose.WithGoMigrations(goose.NewGoMigration(3, &goose.GoFunc{RunTx: migrateProfiles(profiles)}, nil)))
	if err != nil {
		return err
	}
	ctx := context.Background()
	if _, err = provider.Up(ctx); err != nil {
		return err
	}
	q := db.New(conn)
	if err = q.ResumeJobs(ctx, locale.Job.ResumePending); err != nil {
		return err
	}
	return recoverFiles(ctx, dir, q)
}

// The server holds the data directory lock here. A crash may leave a file
// before publication commits, or after deletion commits but before unlink.
// Only reconcile names allocated by this store in its private directories.
func recoverFiles(ctx context.Context, dir string, q *db.Queries) error {
	work := filepath.Join(dir, "work")
	entries, err := os.ReadDir(work)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		id, err := strconv.ParseInt(entry.Name(), 10, 64)
		if err != nil || id < 1 || !entry.IsDir() || strconv.FormatInt(id, 10) != entry.Name() {
			continue
		}
		keep, err := q.RetainWork(ctx, id)
		if err != nil {
			return err
		}
		if !keep {
			if err = os.RemoveAll(filepath.Join(work, entry.Name())); err != nil {
				return err
			}
		}
	}
	for _, folder := range []string{"transcripts", "audio-events"} {
		if err := recoverAssets(ctx, filepath.Join(dir, folder), q); err != nil {
			return err
		}
	}
	return nil
}
func recoverAssets(ctx context.Context, folder string, q *db.Queries) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() {
			continue
		}
		if id, ok := strings.CutSuffix(name, ".json.gz"); ok && digest.MatchString(id) {
			found, err := q.HasTranscript(ctx, id)
			if err != nil {
				return err
			}
			if found {
				continue
			}
		} else if !strings.HasPrefix(name, ".pending-") {
			continue
		}
		if err = os.Remove(filepath.Join(folder, name)); err != nil {
			return err
		}
	}
	return nil
}
