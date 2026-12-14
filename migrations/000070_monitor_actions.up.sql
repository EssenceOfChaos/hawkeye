-- Reset stats: uptime, charts, reports, badges, status pages and client links count a monitor's history from this moment. Null means from the
-- start. Nothing before it is deleted, so clearing it restores the earlier history (what the plan still keeps).
ALTER TABLE monitors ADD COLUMN stats_since timestamptz;

-- Quick maintenance from a monitor's menu can be ended early, so one-off scheduled windows may have ended_at too (it was deploys only).
-- worker-safe: this only widens what the constraint allows; the previous release never sets ended_at on a scheduled window and already reads it
-- for every window (maintenance_window_active).
ALTER TABLE maintenance_windows DROP CONSTRAINT maintenance_windows_ended_only_deploys,
    ADD CONSTRAINT maintenance_windows_ended_deploys_or_one_off CHECK (ended_at IS NULL OR kind = 'deploy' OR repeat = 'none');

-- Quick maintenance from a monitor's menu. maintenance_window_end is when the occurrence of w active at p_at ends (capped by ended_at), or
-- NULL when w isn't active then.
CREATE FUNCTION maintenance_window_end(w maintenance_windows, p_at timestamptz) RETURNS timestamptz
LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN NOT maintenance_window_active(w, p_at) THEN NULL ELSE least(w.ended_at, CASE w.repeat
        WHEN 'none'  THEN w.starts_at + make_interval(mins => w.duration_minutes)
        WHEN 'daily' THEN w.starts_at + floor(extract(epoch FROM p_at - w.starts_at) / 86400) * interval '1 day' + make_interval(mins => w.duration_minutes)
        ELSE              w.starts_at + floor(extract(epoch FROM p_at - w.starts_at) / 604800) * interval '7 days' + make_interval(mins => w.duration_minutes)
    END) END
$$;

-- When the monitor's maintenance ends: the latest end of the active windows covering it (NULL when none).
CREATE FUNCTION monitor_maintenance_until(p_org uuid, p_monitor uuid, p_at timestamptz) RETURNS timestamptz
LANGUAGE sql STABLE AS $$
    SELECT max(maintenance_window_end(w, p_at)) FROM maintenance_windows w
    WHERE w.organization_id = p_org AND maintenance_window_active(w, p_at)
      AND (w.all_monitors OR EXISTS (SELECT 1 FROM maintenance_window_monitors wm WHERE wm.window_id = w.id AND wm.monitor_id = p_monitor))
$$;

-- Whether "End maintenance" on the monitor would end something: an active one-off scheduled window that covers this monitor only.
CREATE FUNCTION monitor_maintenance_endable(p_org uuid, p_monitor uuid, p_at timestamptz) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT EXISTS (SELECT 1 FROM maintenance_windows w
        WHERE w.organization_id = p_org AND w.kind = 'scheduled' AND w.repeat = 'none' AND NOT w.all_monitors AND maintenance_window_active(w, p_at)
          AND (SELECT array_agg(wm.monitor_id) FROM maintenance_window_monitors wm WHERE wm.window_id = w.id) = ARRAY[p_monitor])
$$;
