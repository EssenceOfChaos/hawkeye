DROP INDEX IF EXISTS status_pages_import_source;
DROP INDEX IF EXISTS maintenance_windows_import_source;
DROP INDEX IF EXISTS notification_settings_import_source;
DROP INDEX IF EXISTS monitors_import_source;
ALTER TABLE status_pages DROP COLUMN IF EXISTS import_source, DROP COLUMN IF EXISTS import_source_id;
ALTER TABLE maintenance_windows DROP COLUMN IF EXISTS import_source, DROP COLUMN IF EXISTS import_source_id;
ALTER TABLE notification_settings DROP COLUMN IF EXISTS import_source, DROP COLUMN IF EXISTS import_source_id;
ALTER TABLE monitors DROP COLUMN IF EXISTS import_source, DROP COLUMN IF EXISTS import_source_id;
DROP TABLE IF EXISTS imports;
