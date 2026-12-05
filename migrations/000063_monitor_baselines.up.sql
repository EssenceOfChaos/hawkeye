-- Response-time baselines for "slower than usual" alerts (docs/plan-anomaly-baselines.md): what each monitor's successful response times usually
-- are at each UTC hour of the day, learned by internal/baselines from the hourly histograms (check_rollups.ms_hist) of up to the last 14 days.
--
-- status: learning (too little data to alert on), ready, or frozen (a "slower than usual" slowdown is open, so the slow responses must not be
-- learned as usual; the job leaves the row alone until it is unfrozen).
CREATE TABLE monitor_baselines (
    monitor_id  uuid PRIMARY KEY REFERENCES monitors (id) ON DELETE CASCADE,
    status      text NOT NULL CHECK (status IN ('learning', 'ready', 'frozen')),
    computed_at timestamptz NOT NULL,
    -- md5 of what the monitor requests (kind, method, URL, body, headers, port, locations, workflow steps). When it changes, the old hours describe
    -- a different request: learning starts again from then.
    fingerprint text NOT NULL,
    learn_from  timestamptz,                    -- hours before this are not learned from (NULL: the whole window)
    window_from timestamptz,                    -- the oldest hour that had response times (NULL: none)
    checks      integer NOT NULL CHECK (checks >= 0), -- successful checks learned from
    -- One value per UTC hour of the day (index 0 is 00:00 to 01:00); NULL while there are no response times to learn from.
    p50_ms      integer[] CHECK (p50_ms IS NULL OR cardinality(p50_ms) = 24),
    p90_ms      integer[] CHECK (p90_ms IS NULL OR cardinality(p90_ms) = 24),
    limit_ms    integer[] CHECK (limit_ms IS NULL OR cardinality(limit_ms) = 24),
    CONSTRAINT monitor_baselines_values_together CHECK ((p50_ms IS NULL) = (p90_ms IS NULL) AND (p50_ms IS NULL) = (limit_ms IS NULL)),
    CONSTRAINT monitor_baselines_ready_has_values CHECK (status = 'learning' OR limit_ms IS NOT NULL)
);
-- The job picks the baselines computed longest ago.
CREATE INDEX monitor_baselines_computed_idx ON monitor_baselines (computed_at);
