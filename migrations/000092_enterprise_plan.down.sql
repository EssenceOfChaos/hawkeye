DROP TABLE account_limits;
DELETE FROM plans WHERE code = 'enterprise';
ALTER TABLE plans DROP COLUMN individual_results_days;
