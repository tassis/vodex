-- +goose Up
CREATE TABLE jobs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    vid TEXT NOT NULL DEFAULT '',
    title TEXT NOT NULL DEFAULT '',
    mode TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'queued',
    stage TEXT NOT NULL DEFAULT '等待中',
    progress INTEGER NOT NULL DEFAULT 0,
    request_token TEXT UNIQUE,
    models TEXT NOT NULL DEFAULT 'null' CHECK (json_valid(models)),
    live_minutes INTEGER GENERATED ALWAYS AS (coalesce(json_extract(models,'$.liveMinutes'),0)) STORED,
    wait_since INTEGER NOT NULL DEFAULT 0,
    finishing INTEGER NOT NULL DEFAULT 0,
    cleared INTEGER NOT NULL DEFAULT 0,
    audio_duration REAL NOT NULL DEFAULT 0,
    cleanup INTEGER NOT NULL DEFAULT 0,
    cache_warning TEXT NOT NULL DEFAULT '',
    transcribe_retry TEXT NOT NULL DEFAULT 'null',
    judge_retry TEXT NOT NULL DEFAULT 'null'
);
CREATE INDEX jobs_by_state ON jobs(state, id);

-- Progress has no transcript or event payload. Sections and gaps are small
-- structured values consumed as a whole by the API.
CREATE TABLE job_progress (
    job INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL DEFAULT 0,
    source TEXT NOT NULL DEFAULT '',
    duration REAL NOT NULL DEFAULT 0,
    total INTEGER NOT NULL DEFAULT 0,
    ready INTEGER NOT NULL DEFAULT 0,
    lines INTEGER NOT NULL DEFAULT 0,
    audio_seconds REAL NOT NULL DEFAULT 0,
    work_seconds REAL NOT NULL DEFAULT 0,
    ai INTEGER NOT NULL DEFAULT 0,
    reviewed INTEGER NOT NULL DEFAULT 0,
    scan_total INTEGER NOT NULL DEFAULT 0,
    scanned INTEGER NOT NULL DEFAULT 0,
    candidates INTEGER NOT NULL DEFAULT 0,
    live_through REAL NOT NULL DEFAULT 0,
    live_chunks INTEGER NOT NULL DEFAULT 0,
    last_audio INTEGER NOT NULL DEFAULT 0,
    gaps TEXT NOT NULL DEFAULT 'null',
    sections TEXT NOT NULL DEFAULT 'null'
);
-- +goose StatementBegin
CREATE TRIGGER new_progress AFTER INSERT ON jobs BEGIN
    INSERT INTO job_progress(job) VALUES (NEW.id);
END;
-- +goose StatementEnd

-- One ordered set per analysis. A chat revision owns its own events.
CREATE TABLE events (
    job INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    ordinal INTEGER NOT NULL,
    data TEXT NOT NULL CHECK (json_valid(data)),
    kind TEXT GENERATED ALWAYS AS (json_extract(data,'$.type')) VIRTUAL,
    PRIMARY KEY (job, ordinal)
) WITHOUT ROWID;
CREATE INDEX events_by_kind ON events(job,kind);

CREATE TABLE recordings (
    seq INTEGER PRIMARY KEY AUTOINCREMENT,
    id INTEGER UNIQUE NOT NULL,
    vid TEXT NOT NULL,
    title TEXT NOT NULL,
    duration REAL NOT NULL,
    bytes INTEGER NOT NULL,
    pinned INTEGER NOT NULL
);
CREATE TABLE analysis_profiles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    revision INTEGER NOT NULL DEFAULT 1,
    chosen INTEGER NOT NULL DEFAULT 0,
    builtin INTEGER NOT NULL DEFAULT 0,
    data TEXT NOT NULL
);
CREATE UNIQUE INDEX one_default ON analysis_profiles(chosen) WHERE chosen=1;
CREATE UNIQUE INDEX one_builtin ON analysis_profiles(builtin) WHERE builtin=1;

CREATE TABLE videos (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    vid TEXT UNIQUE,
    title TEXT NOT NULL,
    kind TEXT NOT NULL
);
-- The immutable text and word timings live in transcripts/<fingerprint>.json.gz.
CREATE TABLE transcripts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    fingerprint TEXT UNIQUE NOT NULL,
    vid TEXT NOT NULL,
    title TEXT NOT NULL,
    source TEXT NOT NULL,
    lines INTEGER NOT NULL,
    duration REAL NOT NULL
);
CREATE TABLE transcript_versions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    video INTEGER NOT NULL REFERENCES videos(id),
    producer INTEGER UNIQUE REFERENCES jobs(id) ON DELETE SET NULL,
    asset INTEGER REFERENCES transcripts(id) ON DELETE CASCADE,
    source TEXT NOT NULL DEFAULT '',
    created TEXT DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX version_content ON transcript_versions(asset);
CREATE INDEX version_video ON transcript_versions(video);
CREATE TABLE analyses (
    job INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    version INTEGER NOT NULL REFERENCES transcript_versions(id) ON DELETE RESTRICT,
    created TEXT DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX analysis_source ON analyses(version);
CREATE TABLE final_analyses (
    version INTEGER PRIMARY KEY REFERENCES transcript_versions(id) ON DELETE CASCADE,
    job INTEGER UNIQUE NOT NULL REFERENCES analyses(job) ON DELETE CASCADE
);
CREATE TABLE chat_turns (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    job INTEGER NOT NULL REFERENCES analyses(job) ON DELETE CASCADE,
    data TEXT NOT NULL,
    resolved INTEGER NOT NULL DEFAULT 0,
    child INTEGER REFERENCES jobs(id) ON DELETE SET NULL
);
CREATE INDEX chat_by_job ON chat_turns(job,id);

-- An analysis refers to the version, never a second copy of its asset link.
CREATE VIEW job_sources AS
    SELECT producer AS job, id AS version, video, asset, producer
    FROM transcript_versions WHERE producer IS NOT NULL
    UNION ALL
    SELECT a.job, v.id, v.video, v.asset, v.producer
    FROM analyses a JOIN transcript_versions v ON v.id=a.version
    WHERE a.job IS NOT v.producer;

-- +goose StatementBegin
CREATE TRIGGER prune_empty_version AFTER DELETE ON jobs BEGIN
    DELETE FROM transcript_versions WHERE producer IS NULL AND asset IS NULL;
END;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE TRIGGER rename_video AFTER UPDATE OF title ON jobs WHEN NEW.title<>OLD.title BEGIN
    UPDATE videos SET title=NEW.title WHERE id=(SELECT video FROM transcript_versions WHERE producer=NEW.id);
    UPDATE jobs SET title=NEW.title WHERE id IN (
        SELECT job FROM analyses WHERE version=(SELECT id FROM transcript_versions WHERE producer=NEW.id)
    ) AND id<>NEW.id;
END;
-- +goose StatementEnd
