-- Reset stats: uptime, charts, reports, badges, status pages and client links count a monitor's history from this moment. Null means from the
-- start. Nothing before it is deleted, so clearing it restores the earlier history (what the plan still keeps).
ALTER TABLE monitors ADD COLUMN stats_since timestamptz;
