DELETE FROM waitlist_entries WHERE feature = 'security_monitoring';
ALTER TABLE waitlist_entries
    DROP CONSTRAINT waitlist_entries_feature_check,
    ADD CONSTRAINT waitlist_entries_feature_check CHECK (feature IN ('status_page_subscribers', 'browser_checks'));
