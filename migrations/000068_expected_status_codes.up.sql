-- Several accepted HTTP statuses per check: exact codes ('200', '401') and classes ('2xx'), normalized by checks.ParseStatusCodes. NULL means
-- the old single expected_status_code, or none (any status below 400). expected_status_code is still written when the list is one exact code, so
-- a worker from the previous release, which reads only that column, checks the same thing.
ALTER TABLE monitors ADD COLUMN expected_status_codes text[];
ALTER TABLE monitor_steps ADD COLUMN expected_status_codes text[];
