package prompt

import (
	"encoding/json"
	"errors"
	"strings"
)

type Finding struct {
	Reason  string `json:"reason,omitempty"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	From    int    `json:"from"`
	Focus   int    `json:"focus"`
	To      int    `json:"to"`
}

func DecodeObject(raw string, out any) error {
	if _, tail, ok := strings.Cut(raw, "</think>"); ok {
		raw = tail
	}
	a, z := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if a < 0 || z <= a || json.Unmarshal([]byte(raw[a:z+1]), out) != nil {
		return errors.New("模型回覆的格式無效，請重試")
	}
	return nil
}
