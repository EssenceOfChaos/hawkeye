-- Cron schedules and run times for heartbeats (docs/plan-heartbeat-schedules.md).
--
-- heartbeat_schedule is a cron expression (five fields or an @ alias, internal/cronschedule) read in heartbeat_timezone (an IANA name; NULL
-- means UTC). NULL keeps the period: a ping is due check_interval_seconds after the last. A scheduled heartbeat keeps check_interval_seconds
-- filled with the shortest gap between its runs, so code that reads it keeps working.
--
-- Run times (step 3): a job may ping /start. run_started_at is the current run's start, and heartbeat_max_run_seconds how long a run may take
-- before it counts as failed (NULL: the grace time).
ALTER TABLE monitors
    ADD COLUMN heartbeat_schedule text CHECK (char_length(heartbeat_schedule) BETWEEN 1 AND 100),
    ADD COLUMN heartbeat_timezone text CHECK (char_length(heartbeat_timezone) BETWEEN 1 AND 64),
    ADD COLUMN heartbeat_max_run_seconds integer CHECK (heartbeat_max_run_seconds BETWEEN 60 AND 604800),
    ADD COLUMN run_started_at timestamptz,
    ADD CONSTRAINT monitors_heartbeat_schedule_kind CHECK (
        kind = 'heartbeat' OR (heartbeat_schedule IS NULL AND heartbeat_timezone IS NULL AND heartbeat_max_run_seconds IS NULL AND run_started_at IS NULL));

-- worker-safe: the two constraints below only gain a value, so rows and code of the release before still satisfy them. NOT VALID, as in 000046:
-- existing rows already pass, and validating would read the whole table under the lock DROP CONSTRAINT takes.
ALTER TABLE heartbeat_pings ADD COLUMN run_ms integer CHECK (run_ms >= 0); -- a finish after a start: the run's time, in milliseconds
ALTER TABLE heartbeat_pings DROP CONSTRAINT heartbeat_pings_kind_check;
ALTER TABLE heartbeat_pings ADD CONSTRAINT heartbeat_pings_kind_check CHECK (kind IN ('success', 'fail', 'start')) NOT VALID;

ALTER TABLE check_results DROP CONSTRAINT check_results_error_category_check;
ALTER TABLE check_results ADD CONSTRAINT check_results_error_category_check CHECK (error_category IN
    ('dns', 'connect', 'tls', 'timeout', 'redirect', 'blocked', 'http_status', 'assertion', 'other', 'missed_ping', 'job_failed', 'workflow_config',
     'run_too_long')) NOT VALID;
