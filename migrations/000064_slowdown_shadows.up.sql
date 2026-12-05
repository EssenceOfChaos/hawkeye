-- Shadow mode for "slower than usual" alerts (docs/plan-anomaly-baselines.md, step 3): internal/slowshadow replays new check results against each
-- monitor's baseline exactly as the alerts will, and records the slowdowns that would have opened, without alerting anyone. The staff page reads
-- them to decide whether the alerts are quiet enough to release. Dropped when shadow mode ends.

-- How far the replay has read check_results (by id). NULL: not started (it starts at the newest result, never replaying history).
CREATE TABLE slowdown_shadow_state (
    id         boolean PRIMARY KEY DEFAULT true CHECK (id),
    last_id    bigint,
    started_at timestamptz
);
INSERT INTO slowdown_shadow_state DEFAULT VALUES;

-- Each location's streaks against the monitor's baseline, as monitor_region_state keeps them for fixed thresholds.
CREATE TABLE slowdown_shadow_speed (
    monitor_id    uuid NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    region        text NOT NULL,
    slow          boolean NOT NULL,
    slow_streak   integer NOT NULL CHECK (slow_streak >= 0),
    normal_streak integer NOT NULL CHECK (normal_streak >= 0),
    PRIMARY KEY (monitor_id, region)
);

-- The slowdowns that would have opened. ended_reason: recovered (responses back under the limit), new_normal (still slow after 7 days, so the
-- baseline learned again), stopped (the monitor was deleted or its baseline started learning again).
CREATE TABLE slowdown_shadows (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    monitor_id   uuid NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    started_at   timestamptz NOT NULL,
    resolved_at  timestamptz,
    status       text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    ended_reason text CHECK (ended_reason IN ('recovered', 'new_normal', 'stopped')),
    limit_ms     integer NOT NULL,  -- the hour's limit when it opened
    usual_p50_ms integer NOT NULL,
    usual_p90_ms integer NOT NULL,
    peak_ms      integer NOT NULL,  -- the slowest response above the limit while it was open
    CONSTRAINT slowdown_shadows_resolved_consistent CHECK ((status = 'open') = (resolved_at IS NULL) AND (status = 'open') = (ended_reason IS NULL)),
    CONSTRAINT slowdown_shadows_resolved_after_start CHECK (resolved_at IS NULL OR resolved_at >= started_at)
);
CREATE UNIQUE INDEX slowdown_shadows_one_open_per_monitor ON slowdown_shadows (monitor_id) WHERE status = 'open';
CREATE INDEX slowdown_shadows_started_idx ON slowdown_shadows (started_at);
