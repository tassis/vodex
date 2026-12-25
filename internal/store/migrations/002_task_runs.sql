-- +goose Up
-- Bind a one-click workflow to its original analysis, independently of later
-- rejudgments or changes to the selected final version.
CREATE TABLE task_runs (
    producer INTEGER PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
    analysis INTEGER UNIQUE REFERENCES jobs(id) ON DELETE SET NULL
);
