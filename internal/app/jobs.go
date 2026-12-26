package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"vodex/assets/locale"
	"vodex/internal/domain"
	"vodex/internal/media"
	"vodex/internal/service/captions"
)

func (s *Service) Enqueue(ctx context.Context, b domain.JobRequest) (int64, error) {
	vid := media.VideoID(b.URL)
	if vid == "" && (b.URL != "" || b.Subtitle == "") {
		return 0, errors.New(locale.Job.InvalidVideoURL)
	}
	switch b.Mode {
	case "":
		b.Mode = "auto"
	case "auto", "subs", "audio", "live":
	default:
		return 0, errors.New(locale.Job.InvalidMode)
	}
	if b.Subtitle != "" && len(captions.Parse(b.Subtitle)) == 0 {
		return 0, errors.New(locale.Job.MissingTimestamps)
	}
	if b.Name == "" {
		b.Name = vid
		if vid == "" {
			b.Name = locale.Job.LocalCaptions
		}
	}
	return s.create(ctx, vid, b.Name, b.Mode, b.Subtitle, b.Models, 0)
}

// Profile passes persist validated markers in the timeline between batches.
func (s *Service) Jobs(ctx context.Context) ([]map[string]any, error) {
	jobs, err := s.queries.ListJobs(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(jobs))
	for _, row := range jobs {
		p := row.JobProgress
		count := row.Chapters + row.Highlights + row.Commands
		if row.State != "done" && p.Sections == "null" {
			count = 0
		}
		item := map[string]any{
			"id": row.ID, "vid": row.Vid, "title": row.Title, "mode": row.Mode, "state": row.State,
			"stage": row.Stage, "progress": row.Progress, "count": count, "revision": p.Revision,
			"models": json.RawMessage(row.Models), "asset": row.AssetID, "video": row.VideoID, "version": row.VersionID,
			"sections": json.RawMessage(p.Sections), "cleared": row.Cleared != 0, "final": row.IsFinal,
			"cacheWarning": row.CacheWarning, "transcribeRetry": json.RawMessage(row.TranscribeRetry),
			"judgeRetry": json.RawMessage(row.JudgeRetry),
			"stats": map[string]any{"liveThrough": p.LiveThrough, "duration": p.Duration, "source": p.Source,
				"ready": p.Ready, "total": p.Total, "lines": p.Lines, "reviewed": p.Reviewed, "candidates": p.Candidates,
				"scanned": p.Scanned, "scanTotal": p.ScanTotal},
		}
		if p.Sections != "null" && row.State != "done" {
			item["markerCounts"] = map[string]int64{"chapter": row.Chapters, "highlight": row.Highlights, "commands": row.Commands}
		}
		if progress := s.downloadProgress(row.ID, row.State); progress != nil {
			item["download"] = progress
		}
		if row.Mode == "live" {
			item["waitingSince"] = row.WaitSince
			item["finishing"] = row.Finishing != 0
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *Service) ChangeJob(ctx context.Context, id int64, action, url string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var n int64
	var mode string
	if e := s.db.QueryRowContext(ctx, "SELECT id,mode FROM jobs WHERE id=?", id).Scan(&n, &mode); e != nil {
		return false, e
	}
	if mode == "live" {
		switch action {
		case "finish":
			return s.controlLive(n, "")
		case "resume-live":
			vid := media.VideoID(url)
			if vid == "" {
				return false, errors.New(locale.Job.ResumeURLRequired)
			}
			return s.controlLive(n, vid)
		case "cancel":
			return false, errors.New(locale.Job.FinishLiveFirst)
		case "retry":
			return s.retryLive(n)
		}
	}
	var q string
	args := []any{n}
	switch action {
	case "cancel":
		q = "UPDATE jobs SET state='cancelled',stage=? WHERE id=? AND state IN ('running','queued')"
		args = []any{locale.Job.Paused, n}
	case "retry":
		q = "UPDATE jobs SET state='queued',stage=? WHERE id=? AND state IN ('cancelled','failed')"
		args = []any{locale.Job.ResumePending, n}
	case "final":
		q = `INSERT INTO final_analyses(version,job)
  SELECT a.version,a.job FROM analyses a JOIN jobs j ON j.id=a.job WHERE a.job=? AND j.state='done'
  ON CONFLICT(version) DO UPDATE SET job=excluded.job`
	case "unfinal":
		q = "DELETE FROM final_analyses WHERE job=?"
	case "clear":
		q = "UPDATE jobs SET cleared=1 WHERE id=? AND state='done'"
	case "delete":
		var blocked bool
		if e := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM transcript_versions t JOIN analyses a ON a.version=t.id WHERE t.producer=? AND t.asset IS NULL AND a.job!=t.producer)", n).Scan(&blocked); e != nil {
			return false, e
		}
		if blocked {
			return false, errors.New(locale.Job.RemoveWaitingAnalyses)
		}
		q = "DELETE FROM jobs WHERE id=? AND state NOT IN ('running','queued')"
	default:
		return false, errors.New(locale.Job.UnsupportedAction)
	}
	res, e := s.db.ExecContext(ctx, q, args...)
	if e != nil {
		return false, e
	}
	if count, _ := res.RowsAffected(); count == 0 {
		return false, errors.New(locale.Job.StateChanged)
	}
	for i := range s.lanes {
		if l := &s.lanes[i]; l.active == n && l.cancel != nil {
			l.cancel()
		}
	}
	if action == "delete" {
		if e = os.RemoveAll(s.files.JobDir(n)); e != nil {
			return false, e
		}
	}
	s.notify()
	return true, nil
}
