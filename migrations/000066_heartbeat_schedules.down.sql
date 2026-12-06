ALTER TABLE check_results DROP CONSTRAINT check_results_error_category_check;
ALTER TABLE check_results ADD CONSTRAINT check_results_error_category_check CHECK (error_category IN
    ('dns', 'connect', 'tls', 'timeout', 'redirect', 'blocked', 'http_status', 'assertion', 'other', 'missed_ping', 'job_failed', 'workflow_config')) NOT VALID;
ALTER TABLE heartbeat_pings DROP CONSTRAINT heartbeat_pings_kind_check;
ALTER TABLE heartbeat_pings ADD CONSTRAINT heartbeat_pings_kind_check CHECK (kind IN ('success', 'fail')) NOT VALID;
ALTER TABLE heartbeat_pings DROP COLUMN run_ms;
ALTER TABLE monitors DROP CONSTRAINT monitors_heartbeat_schedule_kind,
    DROP COLUMN run_started_at, DROP COLUMN heartbeat_max_run_seconds, DROP COLUMN heartbeat_timezone, DROP COLUMN heartbeat_schedule;
