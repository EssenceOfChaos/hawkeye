UPDATE monitors SET check_interval_seconds = 30 WHERE check_interval_seconds < 30;

ALTER TABLE monitors DROP CONSTRAINT monitors_check_interval_seconds_check;
ALTER TABLE monitors ADD CONSTRAINT monitors_check_interval_seconds_check CHECK (check_interval_seconds BETWEEN
    CASE WHEN kind = 'heartbeat' THEN 60 ELSE 30 END AND CASE WHEN kind = 'heartbeat' THEN 2592000 ELSE 86400 END) NOT VALID;
