// Package prompts embeds the versioned model instructions and factory rules.
package prompts

import (
	"embed"
	"encoding/json"
	"strings"
)

//go:embed zh-TW/*
var files embed.FS

func read(name string) []byte {
	data, err := files.ReadFile("zh-TW/" + name)
	if err != nil {
		panic(err)
	}
	return data
}

// Text drops the final file newline so editor formatting does not affect cache keys.
func Text(name string) string {
	return strings.TrimSuffix(string(read(name+".txt")), "\n")
}

func DefaultRules() []byte { return read("defaultRules.json") }

var Fragments struct {
	CommandRules                                        string
	CoarseSpan, StandardSpan, DetailedSpan              string
	ArchiveDuration, ChapterExtra, LiveUnit, RuleReason string
	RetryScan, RetryUnit, RetryRules                    string
}

func init() {
	if err := json.Unmarshal(read("fragments.json"), &Fragments); err != nil {
		panic(err)
	}
}
