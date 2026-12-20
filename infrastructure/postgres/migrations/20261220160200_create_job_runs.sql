-- +goose Up
-- Jobs belong to the platform, so this table has no tenant and the app role no
-- access to it.
CREATE TABLE job_runs (
    id             uuid PRIMARY KEY,
    job            text NOT NULL CHECK (job ~ '^[a-z][a-z_]*$'),
    reference_date date NOT NULL,
    scheduled_for  timestamptz NOT NULL,
    trigger        text NOT NULL CHECK (trigger IN ('schedule', 'manual', 'history')),
    requested_by   text NOT NULL,
    status         text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'running', 'succeeded', 'failed')),
    attempts       integer NOT NULL DEFAULT 0,
    run_after      timestamptz NOT NULL,
    started_at     timestamptz,
    finished_at    timestamptz,
    records        integer,
    error          text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CHECK ((status IN ('succeeded', 'failed')) = (finished_at IS NOT NULL))
);

-- Several processes may schedule, but each slot runs once.
CREATE UNIQUE INDEX job_runs_slot ON job_runs (job, scheduled_for) WHERE trigger = 'schedule';
-- The same work is never in the queue twice.
CREATE UNIQUE INDEX job_runs_queued ON job_runs (job, reference_date) WHERE status IN ('waiting', 'running') AND trigger <> 'schedule';
CREATE INDEX job_runs_queue ON job_runs (run_after) WHERE status IN ('waiting', 'running');
CREATE INDEX job_runs_history ON job_runs (job, id DESC);

GRANT SELECT, INSERT ON job_runs TO b3core_admin;
GRANT SELECT, INSERT, UPDATE ON job_runs TO b3core_ingest;

-- +goose Down
DROP TABLE job_runs;
