package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"yt-marker/internal/domain"
	"yt-marker/internal/media"
)

// SubmitTask uses a snapshot of the chosen profile, just like a one-click
// submission in the workbench. The caller never supplies server credentials.
func (s *Service) SubmitTask(ctx context.Context, url, mode string) (domain.Task, error) {
	url = strings.TrimSpace(url)
	if media.VideoID(url) == "" {
		return domain.Task{}, fmt.Errorf("%w，請提供單部 YouTube 影片網址", domain.ErrTaskInput)
	}
	if mode != "auto" && mode != "subs" && mode != "audio" {
		return domain.Task{}, fmt.Errorf("%w，不支援此轉錄模式", domain.ErrTaskInput)
	}
	profiles, err := s.Profiles(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	if len(profiles) == 0 || !profiles[0].Default {
		return domain.Task{}, fmt.Errorf("%w，請先選擇預設分析設定檔", domain.ErrTaskInput)
	}
	if s.cfg.Base == "" {
		return domain.Task{}, fmt.Errorf("%w，請先設定伺服器的模型 API 位址", domain.ErrTaskInput)
	}
	if s.cfg.LLM == "" || (mode != "subs" && s.cfg.ASR == "") {
		return domain.Task{}, fmt.Errorf("%w，請先設定伺服器預設模型", domain.ErrTaskInput)
	}
	models := &domain.Selection{Workflow: true, AI: true, ASR: s.cfg.ASR, LLM: s.cfg.LLM, Profile: &profiles[0]}
	id, err := s.Enqueue(ctx, domain.JobRequest{URL: url, Mode: mode, Models: models})
	if err != nil {
		return domain.Task{}, err
	}
	return s.Task(ctx, id)
}

func (s *Service) Task(ctx context.Context, id int64) (domain.Task, error) {
	row, err := s.queries.GetTask(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Task{}, domain.ErrTaskNotFound
	}
	if err != nil {
		return domain.Task{}, err
	}
	t := domain.Task{TaskID: id, AnalysisID: row.AnalysisID, EventCount: row.EventCount}
	switch {
	case row.AnalysisID == 0:
		t.Phase, t.State, t.Stage = "analysis", "failed", "原始分析已刪除"
	case row.SourceState != "done":
		t.Phase, t.State, t.Stage, t.Progress = "transcription", row.SourceState, row.SourceStage, int(row.SourceProgress)
	default:
		t.Phase, t.State, t.Stage, t.Progress = "analysis", row.AnalysisState, row.AnalysisStage, int(row.AnalysisProgress)
	}
	return t, nil
}
