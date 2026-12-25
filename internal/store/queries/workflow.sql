-- name: SaveVideo :one
INSERT INTO videos(vid,title,kind) VALUES(?,?,?)
ON CONFLICT(vid) DO UPDATE SET title=CASE WHEN videos.title=videos.vid THEN excluded.title ELSE videos.title END
RETURNING id;

-- name: CreateVersion :one
INSERT INTO transcript_versions(video,producer) VALUES(?,?) RETURNING id;

-- name: GetVersion :one
SELECT t.id,coalesce(t.asset,0) AS asset,coalesce(v.vid,'') AS vid,v.title
FROM transcript_versions t JOIN videos v ON v.id=t.video WHERE t.id=?;

-- name: VersionForAsset :one
SELECT id FROM transcript_versions WHERE asset=? ORDER BY id LIMIT 1;

-- name: VersionAsset :one
SELECT coalesce(asset,0) AS asset FROM transcript_versions WHERE id=?;

-- name: CreateAnalysis :exec
INSERT INTO analyses(job,version) VALUES(?,?);

-- name: WaitForVersion :exec
UPDATE jobs SET state='waiting',stage=? WHERE id=?;

-- name: PublishVersion :one
UPDATE transcript_versions SET asset=?,source=? WHERE producer=? RETURNING id;

-- name: ReleaseAnalyses :exec
UPDATE jobs SET state='queued',stage=? WHERE state='waiting'
AND id IN (SELECT job FROM analyses WHERE version=?);

-- name: UnlinkVersion :one
DELETE FROM transcript_versions WHERE id=? AND producer IS NULL
AND NOT EXISTS(SELECT 1 FROM analyses WHERE version=transcript_versions.id)
RETURNING asset;

-- name: DeleteUnusedTranscript :one
DELETE FROM transcripts WHERE transcripts.id=? AND NOT EXISTS(
    SELECT 1 FROM transcript_versions v WHERE v.asset=transcripts.id AND
    (sqlc.arg(keep_versions) OR v.producer IS NOT NULL OR EXISTS(SELECT 1 FROM analyses WHERE version=v.id))
) RETURNING fingerprint;

-- name: TranscriptPage :one
SELECT coalesce(t.fingerprint,'') AS fingerprint,coalesce(v.producer,p.job) AS producer,
       p.ready,coalesce(src.live_chunks,p.live_chunks) AS chunks
FROM job_progress p LEFT JOIN job_sources v ON v.job=p.job
LEFT JOIN transcripts t ON t.id=v.asset LEFT JOIN job_progress src ON src.job=v.producer
WHERE p.job=?;

-- name: LiveInput :one
SELECT coalesce(v.producer,0) AS producer,v.asset IS NOT NULL AS published,
       coalesce(p.live_through,0.0) AS through,coalesce(p.live_chunks,0) AS chunks,
       coalesce(p.duration,0.0) AS duration
FROM analyses a JOIN transcript_versions v ON v.id=a.version
LEFT JOIN job_progress p ON p.job=v.producer WHERE a.job=?;

-- name: WaitForLive :exec
UPDATE jobs SET state=CASE WHEN EXISTS(SELECT 1 FROM job_sources WHERE job=jobs.id AND asset IS NOT NULL)
    THEN 'queued' ELSE 'waiting' END,
    stage=?,progress=0 WHERE id=? AND state='running';

-- name: SaveTranscript :one
INSERT INTO transcripts(fingerprint,vid,title,source,lines,duration)
SELECT sqlc.arg(fingerprint),CASE WHEN mode='live' THEN '' ELSE vid END,title,
       sqlc.arg(source),sqlc.arg(lines),sqlc.arg(duration) FROM jobs WHERE jobs.id=sqlc.arg(job_id)
ON CONFLICT(fingerprint) DO UPDATE SET fingerprint=excluded.fingerprint RETURNING id;

-- name: FinishTranscription :execrows
UPDATE jobs SET state='done',stage=?,progress=100,cleanup=1,wait_since=0,
    finishing=0,transcribe_retry='null' WHERE id=? AND state='running';

-- name: QueueCleanup :exec
UPDATE jobs SET cleanup=1 WHERE id=?;

-- name: PreviousRequest :one
SELECT id FROM jobs WHERE request_token=?;

-- name: CreateJob :one
INSERT INTO jobs(vid,title,mode,models,request_token,stage) VALUES(?,?,?,?,?,?) RETURNING id;

-- name: ListVideos :many
SELECT v.id,coalesce(v.vid,'') AS vid,v.title,v.kind,
    CAST((SELECT json_group_array(json_object(
        'id',t.id,'producer',coalesce(t.producer,0),'asset',coalesce(t.asset,0),
        'source',t.source,'created',t.created,'duration',coalesce(c.duration,0),'lines',coalesce(c.lines,0)))
    FROM transcript_versions t LEFT JOIN transcripts c ON c.id=t.asset WHERE t.video=v.id) AS TEXT) AS versions
FROM videos v WHERE EXISTS(SELECT 1 FROM transcript_versions WHERE video=v.id)
OR EXISTS(SELECT 1 FROM recordings WHERE vid=v.vid) ORDER BY v.id DESC;

-- name: SeedProfile :exec
INSERT INTO analysis_profiles(data,chosen,builtin)
SELECT CAST(sqlc.arg(data) AS TEXT),NOT EXISTS(SELECT 1 FROM analysis_profiles WHERE chosen=1),1 WHERE true
ON CONFLICT(builtin) WHERE builtin=1 DO UPDATE SET data=excluded.data
WHERE analysis_profiles.data<>excluded.data;

-- name: PendingAudio :many
SELECT id,vid,mode,CAST(coalesce(json_extract(models,'$.keepAudio'),0) AS INTEGER) AS pinned
FROM jobs WHERE cleanup=1;

-- name: WaitingForAudio :many
SELECT id FROM jobs WHERE vid=? AND mode='audio' AND state='queued' AND id!=? AND audio_duration=0;

-- name: RetainWork :one
SELECT EXISTS(SELECT 1 FROM jobs WHERE id=? AND (state!='done' OR cleanup=1)) AS keep;

-- name: HasTranscript :one
SELECT EXISTS(SELECT 1 FROM transcripts WHERE fingerprint=?) AS found;
