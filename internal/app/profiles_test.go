package app

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"testing"

	"yt-marker/internal/domain"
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
		r.Header.Set("X-YT-Marker", "1")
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
	copy.ID, copy.Revision, copy.Name = 0, 0, "My version"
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
	must(t, s.Manager.Seed())
	if !reflect.DeepEqual(before, list()) {
		t.Fatal("protected profile or default changed")
	}
	request("POST", "/1/default", edit, 200)
	request("POST", "/2/delete", nil, 200)
	if !reflect.DeepEqual(original, list()) {
		t.Fatal("factory settings changed")
	}
}
