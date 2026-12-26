// Package chat prepares and applies transcript-based edits as new analysis versions.
package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/prompt"
	"vodex/internal/provider"
	"vodex/internal/service/captions"
	"vodex/internal/store"
	"vodex/internal/store/db"
)

type Editor struct {
	db          *sql.DB
	queries     *db.Queries
	files       store.Files
	backend     provider.Chat
	retryDelays []time.Duration
}

func New(conn *sql.DB, files store.Files, model provider.Chat, delays []time.Duration) *Editor {
	return &Editor{db: conn, queries: db.New(conn), files: files, backend: model, retryDelays: delays}
}

type chatTurn struct {
	Batch bool `json:"batch,omitempty"`
	domain.ChatRequest
	Answer   string                 `json:"answer"`
	Evidence []domain.Phrase        `json:"evidence,omitempty"`
	Changes  []chatChange           `json:"changes,omitempty"`
	Rule     *domain.ExtractionRule `json:"rule,omitempty"`
	Read     int                    `json:"read"`
	Total    int                    `json:"total"`
}

type chatChange struct {
	Index  int            `json:"index"`
	Before *domain.Marker `json:"before,omitempty"`
	After  *domain.Marker `json:"after,omitempty"`
}

type chatResponse struct {
	Answer  string
	Cite    []int
	Changes []struct {
		Op    string
		Index int
		Type  string
		prompt.Finding
	}
	Rule *domain.ExtractionRule
}

func (s *Editor) ChatHistory(ctx context.Context, id int64) ([]map[string]any, error) {
	rows, e := s.db.QueryContext(ctx, `SELECT id,data,resolved,coalesce(child,0) FROM chat_turns WHERE job=? ORDER BY id`, id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	history := []map[string]any{}
	for rows.Next() {
		var id, child int64
		var resolved bool
		var data []byte
		if e = rows.Scan(&id, &data, &resolved, &child); e != nil {
			return nil, e
		}
		history = append(history, map[string]any{"id": id, "turn": json.RawMessage(data), "resolved": resolved, "child": child})
	}
	return history, rows.Err()
}

func shorten(s string, n int) string {
	chars := []rune(s)
	if len(chars) > n {
		return string(chars[:n]) + "…"
	}
	return s
}

// Rank five-minute blocks by adjacent characters, which also works on Chinese
// transcripts without whitespace. Always send original lines with stable IDs.
func chatContext(c []domain.Cue, events []domain.Marker, q domain.ChatRequest) (map[int]bool, []any, []map[string]any, error) {
	if q.Target < 0 || q.Target > len(events) {
		return nil, nil, nil, errors.New(locale.Chat.EventNotFound)
	}
	if (q.Start == nil) != (q.End == nil) || q.Start != nil && (*q.Start < 0 || *q.End <= *q.Start) {
		return nil, nil, nil, errors.New(locale.Chat.InvalidRange)
	}
	terms := map[string]bool{}
	chars := []rune(captions.MatchKey(q.Question))
	width := 2
	if len(chars) == 1 {
		width = 1
	}
	for i := width; i <= len(chars); i++ {
		terms[string(chars[i-width:i])] = true
	}
	score := func(text string) int {
		n := 0
		r := []rune(captions.MatchKey(text))
		for i := width; i <= len(r); i++ {
			if terms[string(r[i-width:i])] {
				n++
			}
		}
		return n
	}
	type candidate struct{ i, rank int }
	var index []candidate
	weights := map[int]int{}
	for i, m := range events {
		if q.Start != nil && (m.At < *q.Start || m.At >= *q.End) {
			continue
		}
		value := score(m.Title + m.Summary + m.Text + m.Category)
		if q.Target == i+1 {
			value += 100000
		}
		weights[int(m.At)/300] += value
		index = append(index, candidate{i, value})
	}
	sort.SliceStable(index, func(i, k int) bool { return index[i].rank > index[k].rank })
	// A model may copy a clipped preview back into a proposed edit. Keep
	// titles and summaries intact and limit the number of events instead.
	var summaries []map[string]any
	remaining := 13500
	for _, v := range index[:min(100, len(index))] {
		m := events[v.i]
		size := len([]rune(m.Title)) + len([]rune(m.Summary))
		if size > remaining {
			continue
		}
		remaining -= size
		summaries = append(summaries, map[string]any{"index": v.i + 1, "type": m.Type, "at": m.At, "title": m.Title, "summary": m.Summary, "quote": shorten(m.Text, 60), "category": m.Category})
	}
	var ranked []candidate
	for i, v := range c {
		if q.Start != nil && (v.Start < *q.Start || v.Start >= *q.End) {
			continue
		}
		rank := score(v.Text)*20 + weights[int(v.Start)/300]
		if q.Target > 0 {
			at := events[q.Target-1].At
			if v.Start >= at-180 && v.Start <= at+120 {
				rank += 200000
			}
			if v.Start <= at && v.End >= at {
				rank += 300000
			}
		}
		ranked = append(ranked, candidate{i, rank})
	}
	if len(ranked) == 0 {
		return nil, nil, nil, errors.New(locale.Chat.NoTranscript)
	}
	sort.SliceStable(ranked, func(i, k int) bool { return ranked[i].rank > ranked[k].rank })
	allowed := map[int]bool{}
	budget := 12000
	for _, v := range ranked {
		if len(allowed) >= 360 || budget <= 0 {
			break
		}
		for _, d := range []int{0, -1, 1, -2, 2, -3, 3, -4, 4} {
			i := v.i + d
			if i < 0 || i >= len(c) || allowed[i+1] {
				continue
			}
			if q.Start != nil && (c[i].Start < *q.Start || c[i].Start >= *q.End) {
				continue
			}
			if len(allowed) >= 360 || budget <= 0 {
				break
			}
			allowed[i+1] = true
			budget -= min(500, len([]rune(c[i].Text)))
		}
	}
	var lines []any
	for i, v := range c {
		if allowed[i+1] {
			lines = append(lines, []any{i + 1, v.Start, shorten(v.Text, 500)})
		}
	}
	return allowed, lines, summaries, nil
}

func (s *Editor) AskChat(ctx context.Context, id int64, q domain.ChatRequest) (int64, error) {
	if q.Polish {
		q.Question = locale.Chat.PolishQuestion
		q.Start, q.End = nil, nil
	}
	if strings.TrimSpace(q.Question) == "" || len(q.Question) > 6000 || strings.TrimSpace(q.Model) == "" || len(q.Model) > 512 {
		return 0, errors.New(locale.Chat.InvalidQuestion)
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	var jobID int64
	var fingerprint, shared string
	if e := s.db.QueryRowContext(ctx, `SELECT j.id,t.fingerprint,coalesce(json_extract(j.models,'$.profile.sharedPrompt'),'') FROM jobs j JOIN analyses a ON a.job=j.id JOIN transcript_versions v ON v.id=a.version JOIN transcripts t ON t.id=v.asset WHERE j.id=? AND j.state='done'`, id).Scan(&jobID, &fingerprint, &shared); e != nil {
		return 0, errors.New(locale.Chat.SelectAnalysis)
	}
	c, err := s.files.Read(fingerprint)
	if err != nil {
		return 0, err
	}
	events, err := store.ReadEvents(ctx, s.queries, jobID)
	if err != nil {
		return 0, err
	}
	c = captions.AnalysisCues(c)
	var turn chatTurn
	var e error
	if q.Polish {
		msg, allowed, err := polishInput(c, events, q.Target)
		if err != nil {
			return 0, err
		}
		raw, err := s.chatCompletion(ctx, q.Model, prompt.WithShared(prompt.Polish, shared), msg)
		if err != nil {
			return 0, err
		}
		turn, e = polishDraft(raw, q, allowed, c, events)
	} else {
		turn, e = s.answerChat(ctx, q, jobID, c, events, shared)
	}
	if e != nil {
		return 0, e
	}
	return s.saveChatTurn(ctx, jobID, turn)
}

func (s *Editor) saveChatTurn(ctx context.Context, jobID int64, turn chatTurn) (int64, error) {
	record, e := json.Marshal(turn)
	if e != nil {
		return 0, e
	}
	res, e := s.db.ExecContext(ctx, "INSERT INTO chat_turns(job,data) VALUES(?,?)", jobID, string(record))
	if e != nil {
		return 0, e
	}
	return res.LastInsertId()
}

func (s *Editor) chatCompletion(ctx context.Context, model, instruction string, msg []byte) (string, error) {
	raw, e := s.backend.Chat(ctx, model, instruction, msg, 3000)
	for _, delay := range s.retryDelays {
		if !provider.IsRetryable(e) {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(delay):
		}
		raw, e = s.backend.Chat(ctx, model, instruction, msg, 3000)
	}
	return raw, e
}

func (s *Editor) answerChat(ctx context.Context, q domain.ChatRequest, jobID int64, c []domain.Cue, events []domain.Marker, shared string) (chatTurn, error) {
	allowed, lines, summaries, e := chatContext(c, events, q)
	if e != nil {
		return chatTurn{}, e
	}
	rows, e := s.db.QueryContext(ctx, `SELECT data,resolved,coalesce(child,0) FROM chat_turns WHERE job=? ORDER BY id DESC LIMIT 6`, jobID)
	if e != nil {
		return chatTurn{}, e
	}
	var history []any
	for rows.Next() {
		var prev chatTurn
		var data []byte
		var resolved bool
		var child int64
		if e = rows.Scan(&data, &resolved, &child); e != nil || json.Unmarshal(data, &prev) != nil {
			rows.Close()
			return chatTurn{}, errors.New(locale.Chat.ReadHistory)
		}
		memory := map[string]any{"question": shorten(prev.Question, 500), "answer": shorten(prev.Answer, 800), "target": prev.Target, "rule": prev.Rule, "resolved": resolved, "child": child}
		if len(history) == 0 && !resolved {
			var proposed []any
			for _, change := range prev.Changes[:min(10, len(prev.Changes))] {
				item := map[string]any{"index": change.Index, "remove": change.After == nil}
				if v := change.After; v != nil {
					item["title"] = shorten(v.Title, 60)
					item["summary"] = shorten(v.Summary, 120)
					item["at"] = v.At
				}
				proposed = append(proposed, item)
			}
			memory["draft"] = proposed
		}
		history = append([]any{memory}, history...)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return chatTurn{}, e
	}
	msg, _ := json.Marshal(map[string]any{"question": q.Question, "target": q.Target, "history": history, "lines": lines, "events": summaries, "totalLines": len(c), "totalEvents": len(events)})
	raw, e := s.chatCompletion(ctx, q.Model, prompt.WithShared(prompt.Chat, shared), msg)
	if e != nil {
		return chatTurn{}, e
	}
	var reply chatResponse
	if e = prompt.DecodeObject(raw, &reply); e != nil {
		return chatTurn{}, e
	}
	seen := map[int]bool{}
	for _, m := range summaries {
		seen[m["index"].(int)] = true
	}
	for _, change := range reply.Changes {
		if change.Op != "add" && !seen[change.Index] {
			return chatTurn{}, errors.New(locale.Chat.OutOfScope)
		}
	}
	return reply.validate(q, allowed, c, events)
}

func (reply chatResponse) validate(q domain.ChatRequest, allowed map[int]bool, c []domain.Cue, events []domain.Marker) (chatTurn, error) {
	t := chatTurn{ChatRequest: q, Answer: strings.TrimSpace(reply.Answer), Read: len(allowed), Total: len(c)}
	invalid := errors.New(locale.Chat.InvalidCitation)
	if t.Answer == "" || len(reply.Changes) > 60 {
		return t, invalid
	}
	if reply.Rule != nil {
		r := reply.Rule
		r.Name = strings.TrimSpace(r.Name)
		r.Prompt = strings.TrimSpace(r.Prompt)
		if r.Name == "" || r.Prompt == "" || len(r.Name) > 240 || len(r.Prompt) > 4500 {
			return t, errors.New(locale.Chat.IncompleteRule)
		}
		t.Rule = &domain.ExtractionRule{Name: r.Name, Prompt: r.Prompt, Before: 3, After: 2, Enabled: true, Color: "purple"}
	}
	cited := map[int]bool{}
	for _, id := range reply.Cite {
		if !allowed[id] {
			return t, invalid
		}
		if !cited[id] {
			v := c[id-1]
			t.Evidence = append(t.Evidence, domain.Phrase{At: v.Start, End: v.End, Text: v.Text})
			cited[id] = true
		}
	}
	used := map[int]bool{}
	for _, x := range reply.Changes {
		ch := chatChange{Index: x.Index}
		var m domain.Marker
		if x.Op == "add" {
			if x.Index != 0 || x.Type != "highlight" && x.Type != "chapter" || strings.TrimSpace(x.Title) == "" || strings.TrimSpace(x.Summary) == "" {
				return t, invalid
			}
			m.Type = x.Type
		} else {
			if x.Index < 1 || x.Index > len(events) || used[x.Index] {
				return t, invalid
			}
			used[x.Index] = true
			ch.Before = &events[x.Index-1]
			m = *ch.Before
			if x.Op == "remove" {
				t.Changes = append(t.Changes, ch)
				continue
			}
			if x.Op != "update" {
				return t, invalid
			}
		}
		if strings.TrimSpace(x.Title) != "" {
			m.Title = x.Title
		}
		if strings.TrimSpace(x.Summary) != "" {
			m.Summary = x.Summary
		}
		if x.Reason != "" {
			m.Reason = x.Reason
		}
		if x.Op == "add" || x.From != 0 || x.Focus != 0 || x.To != 0 {
			if !allowed[x.From] || !allowed[x.Focus] || !allowed[x.To] || x.From > x.Focus || x.Focus > x.To {
				return t, invalid
			}
			if m.Type == "chapter" {
				x.Focus = x.From
			}
			v := c[x.Focus-1]
			m.At, m.Text, m.Precise = v.Start, v.Text, false
			m.Excerpt = &domain.Excerpt{Start: c[x.From-1].Start, End: c[x.To-1].End}
		}
		ch.After = &m
		t.Changes = append(t.Changes, ch)
	}
	return t, nil
}

// Applying an immutable draft creates a sibling analysis. The original
// transcript is referenced by ID; no inference or audio work is queued.
func (s *Editor) ResolveChat(ctx context.Context, id, turnID int64, action string) (int64, error) {
	if action != "apply" && action != "discard" {
		return 0, errors.New(locale.API.InvalidAction)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	var record, models []byte
	var source, version, child int64
	var resolved bool
	var vid, title string
	e = tx.QueryRowContext(ctx, `SELECT c.data,c.resolved,coalesce(c.child,0),j.id,j.vid,j.title,a.version,j.models
 FROM chat_turns c JOIN jobs j ON j.id=c.job JOIN analyses a ON a.job=c.job WHERE c.job=? AND c.id=? AND j.state='done'`, id, turnID).Scan(&record, &resolved, &child, &source, &vid, &title, &version, &models)
	if e != nil {
		return 0, errors.New(locale.Chat.DraftNotFound)
	}
	if resolved {
		if child != 0 && action == "apply" {
			return child, nil
		}
		return 0, errors.New(locale.Chat.DraftProcessed)
	}
	var turn chatTurn
	view, err := store.ReadView(ctx, s.queries.WithTx(tx), source)
	if err != nil {
		return 0, err
	}
	var opts domain.Selection
	if json.Unmarshal(record, &turn) != nil || len(turn.Changes) == 0 || json.Unmarshal(models, &opts) != nil {
		return 0, errors.New(locale.Chat.NoDraft)
	}
	if action == "apply" {
		edits := map[int]*domain.Marker{}
		result := []domain.Marker{}
		for _, ch := range turn.Changes {
			if ch.Before == nil {
				result = append(result, *ch.After)
			} else {
				edits[ch.Index] = ch.After
			}
		}
		for i, m := range view.Markers {
			if edit, ok := edits[i+1]; !ok {
				result = append(result, m)
			} else if edit != nil {
				result = append(result, *edit)
			}
		}
		sort.SliceStable(result, func(i, k int) bool { return result[i].At < result[k].At })
		prev := -1
		for i, m := range result {
			if turn.Batch || turn.Polish || m.Type != "chapter" {
				continue
			}
			start := 0.0
			if prev >= 0 {
				if result[prev].At >= m.At {
					return 0, errors.New(locale.Chat.DuplicateChapter)
				}
				result[prev].Excerpt.End = m.At
				start = m.At
			}
			result[i].Excerpt = &domain.Excerpt{Start: start, End: view.Duration}
			prev = i
		}
		view.Markers = result
		opts.EditedFrom = source
		opts.ChatModel = turn.Model
		b, _ := json.Marshal(opts)
		label := fmt.Sprintf(locale.Chat.Revision, source, turn.Model)
		if turn.Batch {
			label = fmt.Sprintf(locale.Chat.CorrectionRevision, source)
		}
		res, e := tx.ExecContext(ctx, "INSERT INTO jobs(vid,title,mode,state,stage,progress,models) VALUES(?,?,'rejudge','done',?,100,?)", vid, title, label, string(b))
		if e != nil {
			return 0, e
		}
		child, e = res.LastInsertId()
		if e != nil {
			return 0, e
		}
		if e = store.AttachAnalysis(ctx, s.queries.WithTx(tx), child, version); e != nil {
			return 0, e
		}
		if err := store.WriteView(ctx, tx, child, view); err != nil {
			return 0, err
		}
	}
	if _, e = tx.ExecContext(ctx, "UPDATE chat_turns SET resolved=1,child=nullif(?,0) WHERE job=? AND id=?", child, source, turnID); e != nil {
		return 0, e
	}
	return child, tx.Commit()
}
