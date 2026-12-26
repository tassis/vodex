package config

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestConfigValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	for _, bad := range []string{
		`{"ffmpegPath":"relative/ffmpeg"}`, `{"nodePath":"node"}`,
		`{"base":"ftp://host"}`, `{"base":"http://user:test-secret@host"}`, `{"base":"http://host/?key=test-secret"}`,
		`{"base":"http://host/#test-secret"}`, `{"key":"test-secret\nheader"}`, `{"retainAudio":-1}`, `{"ai":true}`, `{"key":"test-secret"`,
	} {
		must(t, os.WriteFile(path, []byte(bad), 0600))
		if _, e := Load(dir); e == nil || strings.Contains(e.Error(), "test-secret") {
			t.Fatal("invalid configuration did not fail safely")
		}
	}
	must(t, os.WriteFile(path, []byte(`{"base":" https://example.test/omlx/v1/ "}`), 0600))
	c, e := Load(dir)
	must(t, e)
	if c.Base != "https://example.test/omlx/v1" || c.RetainAudio != 1 {
		t.Fatal("invalid v1 normalization or defaults")
	}
}

func TestInitLocalConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings", "private.json")
	created, err := Init(path)
	must(t, err)
	if !created {
		t.Fatal("missing template")
	}
	info, err := os.Stat(path)
	must(t, err)
	if info.Mode().Perm() != 0600 {
		t.Fatal("non-private permissions")
	}
	b, err := os.ReadFile(path)
	must(t, err)
	var raw map[string]any
	must(t, json.Unmarshal(b, &raw))
	if raw["endpoint"] != "" || raw["secret"] != "" {
		t.Fatal("expected explicit empty connection fields")
	}
	c, err := Read(path)
	must(t, err)
	if !reflect.DeepEqual(c, Default()) {
		t.Fatal("defaults differ")
	}
	custom := []byte(`{"endpoint":"http://localhost:8000","secret":"test-secret","retainAudio":0}`)
	must(t, os.WriteFile(path, custom, 0600))
	created, err = Init(path)
	must(t, err)
	after, err := os.ReadFile(path)
	must(t, err)
	if created || string(after) != string(custom) {
		t.Fatal("existing config changed")
	}
	c, err = Read(path)
	must(t, err)
	if c.Base != "http://localhost:8000/v1" || c.Key != "test-secret" || c.RetainAudio != 0 {
		t.Fatal("local config ignored")
	}
	for _, bad := range []string{
		`{"endpoint":"https://example.test","base":"http://localhost:8"}`,
		`{"secret":"test-secret","key":"different"}`,
		`{"endpoint":"https://example.test/?key=test-secret"}`,
		`{"secret":"test-secret\nheader"}`,
	} {
		must(t, os.WriteFile(path, []byte(bad), 0600))
		if _, err := Read(path); err == nil || strings.Contains(err.Error(), "test-secret") {
			t.Fatal("invalid config did not fail safely")
		}
	}
}

func TestNetworkListener(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "127.0.0.2"} {
		cfg := Default()
		cfg.Listen = ip
		ln, err := cfg.ListenHTTP(0)
		must(t, err)
		addr := ln.Addr().(*net.TCPAddr)
		must(t, ln.Close())
		if addr.IP.String() != ip || addr.Port == 0 {
			t.Fatal(addr)
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
