package app

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"vodex/internal/domain"
	"vodex/internal/service/profile"
)

func TestProtectedFactoryProfile(t *testing.T) {
	s, err := open(t.TempDir())
	must(t, err)
	defer s.db.Close()
	h := s.handler()
	request := func(method, path string, p any, status int) []byte {
		t.Helper()
		body, err := json.Marshal(p)
		must(t, err)
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://127.0.0.1/api/profiles"+path, bytes.NewReader(body))
		r.Header.Set("X-Vodex", "1")
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	list := func() []domain.Profile {
		var items []domain.Profile
		must(t, json.Unmarshal(request("GET", "", nil, 200), &items))
		return items
	}
	original := list()
	if len(original) != 1 || !original[0].Builtin || !original[0].Default || original[0].ID != 1 {
		t.Fatal(original)
	}
	copy := original[0]
	copy.ID, copy.Name = 0, "My version"
	// The caller cannot promote its copy or demote the real factory profile.
	request("POST", "", copy, 200)
	before := list()
	if len(before) != 2 || before[0].Builtin || !before[0].Default || !before[1].Builtin || before[1].Default {
		t.Fatal(before)
	}
	edit := original[0]
	edit.Builtin, edit.Name, edit.Rules = false, "Overwrite", nil
	request("POST", "", edit, 400)
	request("POST", "/1/delete", nil, 400)
	request("POST", "/99/default", nil, 400)
	s.Manager = profile.New(s.dir)
	if !reflect.DeepEqual(before, list()) {
		t.Fatal("protected profile or default changed")
	}
	request("POST", "/1/default", edit, 200)
	request("POST", "/"+strconv.FormatInt(before[0].ID, 10)+"/delete", nil, 200)
	if !reflect.DeepEqual(original, list()) {
		t.Fatal("factory settings changed")
	}
}

func TestPortableProfiles(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	s, err := open(root)
	must(t, err)
	defer s.Close()
	p, err := profile.Factory()
	must(t, err)
	p.ID, p.Name, p.ChapterPrompt = 0, "My rules", "Initial"
	p.SharedPrompt = "Use these names.\nKeep language informal."
	id, err := s.SaveProfile(ctx, p)
	must(t, err)
	list := func(s *Service) []domain.Profile {
		t.Helper()
		items, err := s.Profiles(ctx)
		must(t, err)
		return items
	}
	first := list(s)[0]
	if first.Builtin || !first.Default || first.ID != id || first.ETag == "" || first.SharedPrompt != p.SharedPrompt {
		t.Fatal(first)
	}
	invalid := first
	invalid.SharedPrompt = strings.Repeat("a", 2001)
	if _, err = s.SaveProfile(ctx, invalid); err == nil {
		t.Fatal("accepted an oversized shared prompt")
	}
	edited := first
	edited.ChapterPrompt = "Updated"
	_, err = s.SaveProfile(ctx, edited)
	must(t, err)
	if _, err = s.SaveProfile(ctx, first); err == nil {
		t.Fatal("stale edit accepted")
	}
	folder := filepath.Join(root, "profiles")
	files, err := os.ReadDir(folder)
	must(t, err)
	if len(files) != 2 {
		t.Fatal("expected a single profile and default pointer")
	}
	path := filepath.Join(folder, "My-rules.json")
	data, err := os.ReadFile(path)
	must(t, err)
	var raw map[string]any
	must(t, json.Unmarshal(data, &raw))
	for _, field := range []string{"id", "default", "builtin", "revision", "etag"} {
		if _, ok := raw[field]; ok {
			t.Fatal("unexpected file metadata", field)
		}
	}
	other := t.TempDir()
	dest := filepath.Join(other, "profiles")
	must(t, os.Mkdir(dest, 0700))
	must(t, os.WriteFile(filepath.Join(dest, "imported.json"), data, 0600))
	target, err := open(other)
	must(t, err)
	defer target.Close()
	items := list(target)
	if len(items) != 2 || !items[0].Builtin || !items[0].Default || items[1].Default || !reflect.DeepEqual(items[1].ProfileContent, edited.ProfileContent) {
		t.Fatal("copy changed default or rules", items)
	}
	old := list(s)[0]
	must(t, os.WriteFile(path, bytes.Replace(data, []byte("Updated"), []byte("External"), 1), 0600))
	if got := list(s)[0]; got.ChapterPrompt != "External" || got.ID != id {
		t.Fatal("external edit missing")
	}
	if _, err = s.SaveProfile(ctx, old); err == nil {
		t.Fatal("external edit overwritten")
	}
	must(t, os.WriteFile(path, []byte("{"), 0600))
	if items := list(s); len(items) != 1 || items[0].Default {
		t.Fatal("invalid default silently replaced")
	}
	_, err = s.ChooseProfile(ctx, 1)
	must(t, err)
	if !list(s)[0].Default {
		t.Fatal("factory default was not restored")
	}
}
