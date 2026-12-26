package store

import (
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"vodex/assets/locale"
	"vodex/internal/domain"
)

func TestMigrateProfiles(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	conn, err := sql.Open("sqlite", filepath.Join(dir, "marker.sqlite"))
	check(err)
	files, err := fs.Sub(migrations, "migrations")
	check(err)
	g, err := goose.NewProvider(goose.DialectSQLite3, conn, files)
	check(err)
	_, err = g.UpTo(ctx, 2)
	check(err)
	_, err = conn.Exec("INSERT INTO analysis_profiles(builtin,data) VALUES(1,'{}')")
	check(err)
	for _, name := range []string{"Alpha", "Beta"} {
		data, err := json.Marshal(map[string]any{"revision": 27, "id": 0, "builtin": true, "name": name, "prompt": "Keep this",
			"chapters": true, "detail": locale.Profile.Standard, "threshold": locale.Profile.Standard, "before": 3, "after": 2})
		check(err)
		_, err = conn.Exec("INSERT INTO analysis_profiles(chosen,data) VALUES(?,?)", name == "Alpha", string(data))
		check(err)
	}
	check(conn.Close())
	folder := ProfilesDir(dir)
	check(os.Mkdir(folder, 0700))
	second := filepath.Join(folder, "3-Beta.json")
	check(os.WriteFile(second, []byte("existing"), 0600))
	if db, err := Open(dir); err == nil {
		db.Close()
		t.Fatal("migration should not replace an existing file")
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(folder, name))
		check(err)
		return string(b)
	}
	if read("3-Beta.json") != "existing" || read("default") != "2-Alpha.json\n" {
		t.Fatal("failed migration overwrote a file or lost default")
	}
	check(os.Rename(second, filepath.Join(dir, "conflict")))
	db, err := Open(dir)
	check(err)
	var count int
	check(db.QueryRow("SELECT count(*) FROM sqlite_master WHERE name='analysis_profiles'").Scan(&count))
	if count != 0 {
		t.Fatal("legacy table still active")
	}
	check(db.Close())
	for _, name := range []string{"2-Alpha.json", "3-Beta.json"} {
		var p domain.Profile
		check(json.Unmarshal([]byte(read(name)), &p))
		if p.Builtin || p.Prompt != "Keep this" {
			t.Fatal("wrong data", p)
		}
	}
	check(os.Remove(second))
	db, err = Open(dir)
	check(err)
	check(db.Close())
	if _, err = os.Stat(second); !os.IsNotExist(err) {
		t.Fatal("deleted profile resurrected")
	}
}
