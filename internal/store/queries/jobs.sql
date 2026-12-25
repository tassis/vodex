-- name: ListJobs :many
SELECT j.id, j.vid, j.title, j.mode, j.state, j.stage, j.progress, j.models,
       j.transcribe_retry, j.judge_retry, j.wait_since, j.finishing, j.cleared, j.cache_warning,
       coalesce(s.version,0) AS version_id, coalesce(s.asset,0) AS asset_id, coalesce(s.video,0) AS video_id,
       f.job IS NOT NULL AS is_final, sqlc.embed(p),
       coalesce(n.chapters,0) AS chapters, coalesce(n.highlights,0) AS highlights, coalesce(n.commands,0) AS commands
FROM jobs j
JOIN job_progress p ON p.job=j.id
LEFT JOIN job_sources s ON s.job=j.id
LEFT JOIN final_analyses f ON f.job=j.id
LEFT JOIN (
    SELECT job, count(*) FILTER (WHERE kind='chapter') AS chapters,
           count(*) FILTER (WHERE kind='highlight') AS highlights,
           count(*) FILTER (WHERE kind NOT IN ('chapter','highlight')) AS commands
    FROM events GROUP BY job
) n ON n.job=j.id
ORDER BY j.id DESC;

-- name: ClaimJob :one
UPDATE jobs SET state='running',stage=?
WHERE id=(
    SELECT j.id FROM jobs j
    WHERE j.mode!='live' AND (
        j.state='queued' OR (j.state='waiting' AND j.live_minutes>0 AND EXISTS (
            SELECT 1 FROM job_sources s
            JOIN job_progress src ON src.job=s.producer
            JOIN job_progress dst ON dst.job=s.job
            WHERE s.job=j.id AND s.asset IS NULL AND src.live_through>dst.live_through
        ))
    ) AND (sqlc.arg(lane)=-1 OR sqlc.arg(lane)=CASE
        WHEN j.mode!='rejudge' THEN 0 WHEN j.live_minutes>0 THEN 2 ELSE 1 END)
    ORDER BY j.id LIMIT 1
)
RETURNING id, vid, mode;

-- name: Progress :one
SELECT * FROM job_progress WHERE job=?;

-- name: SaveProgress :execrows
UPDATE job_progress SET revision=revision+1, source=?, duration=?, total=?, ready=?, lines=?,
    audio_seconds=?, work_seconds=?, ai=?, reviewed=?, scan_total=?, scanned=?, candidates=?,
    live_through=?, live_chunks=?, last_audio=?, gaps=?, sections=? WHERE job=?;

-- name: GetEvents :many
SELECT data FROM events WHERE job=? ORDER BY ordinal;

-- name: ReplaceEvents :exec
INSERT INTO events(job,ordinal,data)
SELECT sqlc.arg(job_id), key, value FROM json_each(sqlc.arg(markers)) WHERE true
ON CONFLICT(job,ordinal) DO UPDATE SET data=excluded.data WHERE data<>excluded.data;

-- name: TrimEvents :exec
DELETE FROM events WHERE job=? AND ordinal>=?;

-- name: JobModels :one
SELECT models FROM jobs WHERE id=?;

-- name: JobDuration :one
SELECT audio_duration FROM jobs WHERE id=?;

-- name: SetDuration :exec
UPDATE jobs SET audio_duration=? WHERE id=?;

-- name: ResumeJobs :exec
UPDATE jobs SET state='queued',stage=? WHERE state='running';

-- name: LoadTranscript :one
SELECT t.fingerprint, t.source, t.duration FROM transcripts t
JOIN job_sources s ON s.asset=t.id WHERE s.job=?;

-- name: FinishJob :execrows
UPDATE jobs SET state='done',stage=?,progress=100,transcribe_retry='null',judge_retry='null'
WHERE id=? AND state='running';
