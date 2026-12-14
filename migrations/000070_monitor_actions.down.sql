DROP FUNCTION monitor_maintenance_endable(uuid, uuid, timestamptz);
DROP FUNCTION monitor_maintenance_until(uuid, uuid, timestamptz);
DROP FUNCTION maintenance_window_end(maintenance_windows, timestamptz);
-- A scheduled window ended early keeps its shortened length instead.
UPDATE maintenance_windows SET duration_minutes = greatest(1, ceil(extract(epoch FROM ended_at - starts_at) / 60)::int), ended_at = NULL
    WHERE kind = 'scheduled' AND ended_at IS NOT NULL;
ALTER TABLE maintenance_windows DROP CONSTRAINT maintenance_windows_ended_deploys_or_one_off,
    ADD CONSTRAINT maintenance_windows_ended_only_deploys CHECK (ended_at IS NULL OR kind = 'deploy');
ALTER TABLE monitors DROP COLUMN stats_since;
