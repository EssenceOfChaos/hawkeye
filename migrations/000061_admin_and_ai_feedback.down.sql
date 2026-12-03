DROP INDEX waitlist_entries_announce_idx;
ALTER TABLE waitlist_entries DROP COLUMN announce_after, DROP COLUMN announce_attempts;
DROP TABLE waitlist_announcements;
DROP TABLE ai_analysis_feedback;
ALTER TABLE incident_analyses DROP COLUMN facts;
