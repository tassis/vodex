package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"yt-marker/assets/locale"
	"yt-marker/internal/domain"
	"yt-marker/internal/store/db"
)

func progressView(p db.JobProgress) (domain.Timeline, error) {
	v := domain.Timeline{Source: p.Source, Duration: p.Duration, Total: int(p.Total), Ready: int(p.Ready), Lines: int(p.Lines),
		AudioSeconds: p.AudioSeconds, WorkSeconds: p.WorkSeconds, AI: p.Ai != 0, Reviewed: int(p.Reviewed),
		ScanTotal: int(p.ScanTotal), Scanned: int(p.Scanned), Candidates: int(p.Candidates), LiveThrough: p.LiveThrough,
		LiveChunks: int(p.LiveChunks), LastAudio: p.LastAudio}
	if err := json.Unmarshal([]byte(p.Gaps), &v.LiveGaps); err != nil {
		return v, err
	}
	err := json.Unmarshal([]byte(p.Sections), &v.Sections)
	return v, err
}

func ReadEvents(ctx context.Context, q *db.Queries, id int64) ([]domain.Marker, error) {
	rows, err := q.GetEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	events := make([]domain.Marker, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal([]byte(row), &events[i]); err != nil {
			return nil, err
		}
	}
	return events, nil
}

func ReadView(ctx context.Context, q *db.Queries, id int64) (domain.Timeline, error) {
	p, err := q.Progress(ctx, id)
	if err != nil {
		return domain.Timeline{}, err
	}
	view, err := progressView(p)
	if err != nil {
		return domain.Timeline{}, err
	}
	view.Markers, err = ReadEvents(ctx, q, id)
	return view, err
}

// Keep the revision, finished window boundary and ordered events consistent.
// The upsert leaves unchanged rows alone. A shortened result drops its tail.
func WriteView(ctx context.Context, tx *sql.Tx, id int64, v domain.Timeline) error {
	q := db.New(tx)
	sections, err := json.Marshal(v.Sections)
	if err != nil {
		return err
	}
	gaps, err := json.Marshal(v.LiveGaps)
	if err != nil {
		return err
	}
	params := db.SaveProgressParams{Job: id, Source: v.Source, Duration: v.Duration, Total: int64(v.Total),
		Ready: int64(v.Ready), Lines: int64(v.Lines), AudioSeconds: v.AudioSeconds, WorkSeconds: v.WorkSeconds,
		Reviewed: int64(v.Reviewed), ScanTotal: int64(v.ScanTotal), Scanned: int64(v.Scanned),
		Candidates: int64(v.Candidates), LiveThrough: v.LiveThrough, LiveChunks: int64(v.LiveChunks),
		LastAudio: v.LastAudio, Gaps: string(gaps), Sections: string(sections)}
	if v.AI {
		params.Ai = 1
	}
	n, err := q.SaveProgress(ctx, params)
	if err != nil {
		return err
	}
	if n != 1 {
		return sql.ErrNoRows
	}
	if len(v.Markers) > 0 {
		raw, err := json.Marshal(v.Markers)
		if err != nil {
			return err
		}
		if err = q.ReplaceEvents(ctx, db.ReplaceEventsParams{JobID: id, Markers: string(raw)}); err != nil {
			return err
		}
	}
	return q.TrimEvents(ctx, db.TrimEventsParams{Job: id, Ordinal: int64(len(v.Markers))})
}

func AttachAnalysis(ctx context.Context, q *db.Queries, job, version int64) error {
	asset, err := q.VersionAsset(ctx, version)
	if err == sql.ErrNoRows {
		return errors.New(locale.Job.SourceRemoved)
	}
	if err != nil {
		return err
	}
	if err = q.CreateAnalysis(ctx, db.CreateAnalysisParams{Job: job, Version: version}); err != nil {
		return err
	}
	if asset > 0 {
		return nil
	}
	return q.WaitForVersion(ctx, db.WaitForVersionParams{Stage: locale.Job.WaitingForTranscript, ID: job})
}
