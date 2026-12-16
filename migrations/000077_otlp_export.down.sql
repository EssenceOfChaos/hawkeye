DROP TABLE IF EXISTS otlp_span_queue;
DROP TABLE IF EXISTS otlp_exports;
ALTER TABLE plans DROP COLUMN IF EXISTS otlp_export_enabled;
