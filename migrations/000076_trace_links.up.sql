-- A monitor's trace link: an address with {trace_id} in it, filled in with a check's trace ID wherever the ID is shown (docs/plan-tracing.md).
ALTER TABLE monitors ADD COLUMN trace_url text;
-- The trace ID the confirming check sent, so the incident and its outage alerts can link to the trace.
ALTER TABLE incident_snapshots ADD COLUMN trace_id text;
