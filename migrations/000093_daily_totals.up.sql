-- Daily totals of check results (internal/rollups, docs/plan-daily-totals.md): the hourly totals of check_rollups added up again by UTC day, so long
-- ranges read one row for each monitor and day instead of 24. Always exactly the sum of the day's rows in check_rollups, which stay.
CREATE TABLE check_rollup_days (
    monitor_id     uuid NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    day            date NOT NULL, -- UTC
    in_maintenance boolean NOT NULL,
    checks         integer NOT NULL CHECK (checks > 0),
    successes      integer NOT NULL CHECK (successes BETWEEN 0 AND checks),
    ms_sum         bigint NOT NULL CHECK (ms_sum >= 0),
    ms_count       integer NOT NULL CHECK (ms_count BETWEEN 0 AND successes),
    ms_max         integer CHECK (ms_max >= 0),
    dns_ms_sum     bigint NOT NULL DEFAULT 0,
    connect_ms_sum bigint NOT NULL DEFAULT 0,
    tls_ms_sum     bigint NOT NULL DEFAULT 0,
    wait_ms_sum    bigint NOT NULL DEFAULT 0,
    phase_count    integer NOT NULL DEFAULT 0,
    PRIMARY KEY (monitor_id, day, in_maintenance)
);
-- The rollup job replaces whole days across every monitor.
CREATE INDEX check_rollup_days_day_idx ON check_rollup_days (day);

-- days_through is the day before which every day's totals are complete (NULL: none yet; the job builds them from the hourly totals).
-- days_seen_id is seen_id as the job last left it. When they differ, a release that knows no daily totals has changed hours since, or someone
-- asked for a rebuild, so the job builds the days again.
ALTER TABLE rollup_state ADD COLUMN days_through date, ADD COLUMN days_seen_id bigint;
