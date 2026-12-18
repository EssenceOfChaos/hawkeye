-- Private locations launched (docs/plan-private-locations.md) and their launch was announced from the staff page with no one on the list, so
-- their "Get notified" waitlist is retired: the key is no longer accepted. The announcement's record stays in waitlist_announcements.
-- worker-safe: the release before this one refuses private_locations sign-ups already, because the feature's launch was announced.
DELETE FROM waitlist_entries WHERE feature = 'private_locations';
ALTER TABLE waitlist_entries
    DROP CONSTRAINT waitlist_entries_feature_check,
    ADD CONSTRAINT waitlist_entries_feature_check CHECK (feature IN ('status_page_subscribers', 'browser_checks'));
