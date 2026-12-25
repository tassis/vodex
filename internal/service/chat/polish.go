package chat

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"yt-marker/internal/domain"
	"yt-marker/internal/prompt"
)

// Limit a copy edit to its own excerpt. IDs refer to the original cue slice
// used by chat validation, never to a model-selected time range.
func polishInput(c []domain.Cue, events []domain.Marker, target int) ([]byte, map[int]bool, error) {
	if target < 1 || target > len(events) {
		return nil, nil, errors.New("請選擇要潤飾的事件")
	}
	m := events[target-1]
	start, end := m.At-30, m.At+30
	if m.Excerpt != nil {
		start, end = m.Excerpt.Start, m.Excerpt.End
	}
	var ids []int
	for i, q := range c {
		if (q.Start >= start && q.Start < end) || q.Start == m.At {
			ids = append(ids, i)
		}
	}
	if len(ids) == 0 {
		return nil, nil, errors.New("這一段沒有可供核對的原句")
	}
	// Sample across the whole chapter when the transcript exceeds the input budget.
	allowed := map[int]bool{}
	var lines [][2]any
	n := min(360, len(ids))
	for k := 0; k < n; k++ {
		id := ids[k*(len(ids)-1)/max(1, n-1)]
		allowed[id+1] = true
		lines = append(lines, [2]any{id + 1, shorten(c[id].Text, min(500, 12000/n))})
	}
	msg, err := json.Marshal(map[string]any{"type": m.Type, "title": m.Title, "summary": m.Summary, "lines": lines})
	return msg, allowed, err
}

func polishDraft(raw string, q domain.ChatRequest, allowed map[int]bool, c []domain.Cue, events []domain.Marker) (chatTurn, error) {
	var edit struct {
		Title, Summary string
		Cite           []int
	}
	if err := prompt.DecodeObject(raw, &edit); err != nil {
		return chatTurn{}, err
	}
	edit.Title, edit.Summary = strings.TrimSpace(edit.Title), strings.TrimSpace(edit.Summary)
	if edit.Title == "" || edit.Summary == "" || len(edit.Cite) < 1 || len(edit.Cite) > 3 || utf8.RuneCountInString(edit.Title) > 80 || utf8.RuneCountInString(edit.Summary) > 300 {
		return chatTurn{}, errors.New("未取得有原句支持的標題和摘要，請核對逐字稿後重試")
	}
	reply := chatResponse{Answer: "這是潤飾草稿，僅調整標題和摘要。", Cite: edit.Cite}
	turn, err := reply.validate(q, allowed, c, events)
	if err != nil {
		return chatTurn{}, err
	}
	before := events[q.Target-1]
	if edit.Title == before.Title && edit.Summary == before.Summary {
		turn.Answer = "模型建議保留原標題和摘要。"
		return turn, nil
	}
	after := before
	after.Title, after.Summary = edit.Title, edit.Summary
	turn.Changes = []chatChange{{Index: q.Target, Before: &before, After: &after}}
	return turn, nil
}
