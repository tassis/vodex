package captions

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/longbridgeapp/opencc"

	"yt-marker/assets/locale"
)

// The converter and its dictionaries live in the binary. Only search keys
// go through OpenCC. Quotes, model inputs and stored cues retain their spelling.
var searchConverter = func() *opencc.OpenCC {
	cc, err := opencc.New("tw2s")
	if err != nil {
		panic(err)
	}
	return cc
}()

func MatchKey(text string) string {
	han := false
	folded := strings.Map(func(r rune) rune {
		switch {
		case r >= 0xff01 && r <= 0xff5e:
			r -= 0xfee0
		case r == 0x3000:
			return ' '
		case !han && unicode.Is(unicode.Han, r):
			han = true
		}
		return unicode.ToLower(r)
	}, text)
	folded = clean.ReplaceAllString(folded, "")
	if !han {
		return folded
	}
	converted, err := searchConverter.Convert(folded)
	if err != nil {
		return folded
	}
	return converted
}

func KeywordKeys(raw string, key func(string) string) []string {
	seen := map[string]bool{}
	var terms []string
	for _, s := range strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(locale.Patterns.KeywordSeparators, r) }) {
		if t := key(s); t != "" && !seen[t] {
			terms = append(terms, t)
			seen[t] = true
		}
	}
	return terms
}

var clean = regexp.MustCompile(locale.Patterns.Punctuation)

func Normalize(t string) string { return clean.ReplaceAllString(strings.ToLower(t), "") }
