-- "Slower than usual" alerts, step 4 (docs/plan-anomaly-baselines.md, section 4): a monitor's slow-response alerts get a mode. Off, "slower than
-- slow_threshold_ms" (as before) or "slower than usual" (slow_usual: the limit its baseline learned for the hour). One mode at a time, so a monitor
-- still has at most one open slowdown and every alert has one meaning.
ALTER TABLE monitors ADD COLUMN slow_usual boolean NOT NULL DEFAULT false;
ALTER TABLE monitors ADD CONSTRAINT monitors_slow_one_mode CHECK (NOT (slow_usual AND slow_threshold_ms IS NOT NULL));

-- A slowdown says which mode opened it. A "usual" one keeps the hour's usual range (p50 to p90) it was measured against, and how it ended:
-- recovered (back within the usual range) or new_normal (still slower after a week: the baseline learns again, and new_p50_ms/new_p90_ms are the
-- range it now treats as usual, read from the last days' hourly histograms; NULL when there were none). ended_reason stays NULL for a slowdown
-- closed quietly (settings changed, monitor paused).
ALTER TABLE slowdowns ADD COLUMN kind text NOT NULL DEFAULT 'threshold' CHECK (kind IN ('threshold', 'usual')),
    ADD COLUMN usual_p50_ms integer,
    ADD COLUMN usual_p90_ms integer,
    ADD COLUMN ended_reason text CHECK (ended_reason IN ('recovered', 'new_normal')),
    ADD COLUMN new_p50_ms integer,
    ADD COLUMN new_p90_ms integer;
