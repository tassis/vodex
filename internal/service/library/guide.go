package library

import (
	"context"
	"database/sql"

	"yt-marker/internal/domain"
)

func (s *Catalog) Guide(ctx context.Context, id int64) (domain.Guide, error) {
	var data domain.Guide
	var state string
	// A joined live recording can span multiple video IDs. Its clock is local.
	err := s.db.QueryRowContext(ctx, `SELECT j.id,j.title,j.state,coalesce(a.version,0),f.job IS NOT NULL,
 CASE WHEN j.mode='live' OR v.kind='live' THEN '' ELSE coalesce(v.vid,j.vid,'') END
 FROM jobs j LEFT JOIN analyses a ON a.job=j.id
 LEFT JOIN final_analyses f ON f.job=j.id
 LEFT JOIN transcript_versions t ON t.id=a.version LEFT JOIN videos v ON v.id=t.video
 WHERE j.id=?`, id).Scan(&data.ID, &data.Title, &state, &data.Version, &data.Final, &data.Vid)

	if err == sql.ErrNoRows {
		return data, domain.ErrGuideNotFound
	}
	if err != nil {
		return data, err
	}
	data.Partial = state != "done"
	data.View, err = s.Timeline(ctx, id)
	return data, err
}
