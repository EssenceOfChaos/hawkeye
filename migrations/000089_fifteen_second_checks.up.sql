-- The engine can check a website, API or TCP port every 15 seconds (docs/plan-fifteen-second-checks.md). No plan allows it yet: every plan's own
-- minimum stays as it is. Heartbeats keep their 60-second floor here; DNS (30 seconds) and multi-step API checks (60) keep theirs in the
-- application.
--
-- NOT VALID: the new rule only widens the old one, so existing rows already satisfy it; validating would read the whole table under the lock.
ALTER TABLE monitors DROP CONSTRAINT monitors_check_interval_seconds_check;
ALTER TABLE monitors ADD CONSTRAINT monitors_check_interval_seconds_check CHECK (check_interval_seconds BETWEEN
    CASE WHEN kind = 'heartbeat' THEN 60 ELSE 15 END AND CASE WHEN kind = 'heartbeat' THEN 2592000 ELSE 86400 END) NOT VALID;
