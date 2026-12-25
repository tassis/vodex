package auth

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPasswordStorage(t *testing.T) {
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	if a, err := Load(dir); err != nil || a != nil {
		t.Fatal("missing password should require setup")
	}
	path := filepath.Join(dir, passwordFile)
	password := []byte("pässword:sample")
	must(t, CreatePassword(dir, password))
	if err := CreatePassword(dir, []byte("overwrite")); !os.IsExist(err) {
		t.Fatal("setup overwrote a password")
	}
	info, err := os.Stat(path)
	must(t, err)
	hash, err := os.ReadFile(path)
	must(t, err)
	if info.Mode().Perm() != 0600 || bytes.Contains(hash, password) {
		t.Fatal("unsafe password storage")
	}
	for _, invalid := range []string{"", "   ", "two\nlines", strings.Repeat("x", 73)} {
		if err := SavePassword(dir, []byte(invalid)); err == nil {
			t.Fatal("invalid password accepted")
		}
	}
	req := httptest.NewRequest("GET", "http://localhost/", nil)
	req.SetBasicAuth("admin", string(password))
	a, err := Load(dir)
	must(t, err)
	if !a.Authorized(req) {
		t.Fatal("original password lost")
	}
	must(t, SavePassword(dir, []byte("replacement")))
	next, err := Load(dir)
	must(t, err)
	if next.Authorized(req) {
		t.Fatal("old password accepted on restart")
	}
	req.SetBasicAuth("admin", "replacement")
	if !next.Authorized(req) {
		t.Fatal("new password rejected")
	}
	must(t, os.WriteFile(path, []byte("bad hash"), 0600))
	if _, err := Load(dir); err == nil {
		t.Fatal("corrupt file must not disable authentication")
	}
}
