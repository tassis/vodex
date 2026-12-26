package tests

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

func TestSourceLanguage(t *testing.T) {
	root := os.DirFS("..")
	err := fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch path {
			case ".", "cmd", "internal", "assets", "web", "tests", "docs":
				return nil
			case "assets/locale/zh-TW", "assets/prompts/zh-TW", "assets/guide", "web/dist", "web/node_modules":
				return filepath.SkipDir
			}
			if !strings.Contains(path, "/") || entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		switch filepath.Ext(path) {
		case ".go", ".sql", ".md", ".sh", ".py":
		case ".js", ".mjs", ".ts", ".json", ".txt", ".html":
			if strings.HasPrefix(path, "web/") || !strings.Contains(path, "/") {
				return nil
			}
		default:
			return nil
		}
		data, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if strings.IndexFunc(line, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
				t.Errorf("%s:%d: move Chinese text to localized assets or testdata", path, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
