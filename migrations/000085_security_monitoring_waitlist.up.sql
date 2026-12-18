-- "Get notified" for security monitoring, offered on the website security report (docs/plan-security-report.md): the sign-up count helps decide
-- whether it is built.
ALTER TABLE waitlist_entries
    DROP CONSTRAINT waitlist_entries_feature_check,
    ADD CONSTRAINT waitlist_entries_feature_check CHECK (feature IN ('status_page_subscribers', 'browser_checks', 'security_monitoring'));
