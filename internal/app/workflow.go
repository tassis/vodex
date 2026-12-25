package app

import (
	"context"
	"database/sql"
	"errors"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/store/db"
)

func newVersion(ctx context.Context, q *db.Queries, producer int64, vid, title, mode string) (int64, error) {
	kind := "archive"
	if mode == "live" {
		vid = ""
		kind = "live"
	} else if vid == "" {
		kind = "local"
	}
	video, err := q.SaveVideo(ctx, db.SaveVideoParams{Vid: sql.NullString{String: vid, Valid: vid != ""}, Title: title, Kind: kind})
	if err != nil {
		return 0, err
	}
	return q.CreateVersion(ctx, db.CreateVersionParams{Video: video, Producer: sql.NullInt64{Int64: producer, Valid: true}})
}

func (s *Service) JudgeVersion(ctx context.Context, id int64, models domain.Selection) (int64, error) {
	v, err := s.queries.GetVersion(ctx, id)
	if err != nil {
		return 0, errors.New(locale.Job.VersionNotFound)
	}
	models.Version = v.ID
	models.Only = false
	return s.create(ctx, v.Vid, v.Title, "rejudge", "", &models, v.Asset)
}

func (j *job) publishVersion(q *db.Queries, asset int64, source string) error {
	version, err := q.PublishVersion(j.ctx, db.PublishVersionParams{Asset: sql.NullInt64{Int64: asset, Valid: true}, Source: source, Producer: sql.NullInt64{Int64: j.id, Valid: true}})
	if err != nil {
		return err
	}
	return q.ReleaseAnalyses(j.ctx, db.ReleaseAnalysesParams{Stage: locale.Job.WaitingForAnalysis, Version: version})
}
