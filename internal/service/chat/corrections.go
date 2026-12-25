package chat

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/store"
)

// One literal pass over display text. Never edit transcript evidence, tags,
// times, or recursively replace a name introduced by another correction.
func correctionDraft(events []domain.Marker, pairs []domain.Replacement) (chatTurn, error) {
	var turn chatTurn
	if len(pairs) < 1 || len(pairs) > 100 {
		return turn, errors.New(locale.Chat.ReplacementCount)
	}
	names := map[string]bool{}
	var descriptions []string
	for i := range pairs {
		p := &pairs[i]
		p.From, p.To = strings.TrimSpace(p.From), strings.TrimSpace(p.To)
		if p.From == "" || p.To == "" || p.From == p.To || len(p.From) > 240 || len(p.To) > 240 || names[p.From] || strings.ContainsAny(p.From+p.To, "\r\n") {
			return turn, fmt.Errorf(locale.Chat.InvalidReplacement, i+1)
		}
		names[p.From] = true
		descriptions = append(descriptions, p.From+" → "+p.To)
	}
	sort.SliceStable(pairs, func(i, j int) bool { return len(pairs[i].From) > len(pairs[j].From) })
	var args []string
	for _, p := range pairs {
		args = append(args, p.From, p.To)
	}
	replace := strings.NewReplacer(args...)
	turn.Question = locale.Chat.Corrections + "\n" + strings.Join(descriptions, "\n")
	turn.Model = locale.Chat.Corrections
	turn.Batch = true
	total := 0
	for i, before := range events {
		after := before
		after.Title = replace.Replace(before.Title)
		after.Summary = replace.Replace(before.Summary)
		after.Reason = replace.Replace(before.Reason)
		if before.Title == after.Title && before.Summary == after.Summary && before.Reason == after.Reason {
			continue
		}
		total += len(after.Title) + len(after.Summary) + len(after.Reason)
		if total > 4<<20 {
			return chatTurn{}, errors.New(locale.Chat.ReplacementTooLong)
		}
		turn.Changes = append(turn.Changes, chatChange{Index: i + 1, Before: &events[i], After: &after})
	}
	if len(turn.Changes) == 0 {
		return turn, errors.New(locale.Chat.NoMatches)
	}
	turn.Answer = fmt.Sprintf(locale.Chat.Changes, len(turn.Changes))
	return turn, nil
}

func (s *Editor) CorrectText(ctx context.Context, jobID int64, pairs []domain.Replacement) (int64, error) {
	var id int64
	if err := s.db.QueryRowContext(ctx, `SELECT j.id FROM jobs j JOIN analyses a ON a.job=j.id WHERE j.id=? AND j.state='done'`, jobID).Scan(&id); err != nil {
		return 0, errors.New(locale.Chat.AnalysisNotFound)
	}
	events, err := store.ReadEvents(ctx, s.queries, id)
	if err != nil {
		return 0, err
	}
	turn, err := correctionDraft(events, pairs)
	if err != nil {
		return 0, err
	}
	return s.saveChatTurn(ctx, id, turn)
}
