-- name: LinkTask :exec
INSERT INTO task_runs(producer, analysis) VALUES (?,?);

-- name: GetTask :one
SELECT t.producer, coalesce(t.analysis,0) AS analysis_id,
       p.state AS source_state, p.stage AS source_stage, p.progress AS source_progress,
       coalesce(a.state,'') AS analysis_state, coalesce(a.stage,'') AS analysis_stage,
       coalesce(a.progress,0) AS analysis_progress,
       (SELECT count(*) FROM events WHERE job=t.analysis) AS event_count
FROM task_runs t JOIN jobs p ON p.id=t.producer
LEFT JOIN jobs a ON a.id=t.analysis WHERE t.producer=?;
