-- Incident causes no longer end with "(confirmed by an immediate re-check)": the cause says what failed, and the docs say how outages are
-- confirmed. This takes the note off incidents recorded before. Only rows that have it are touched.
UPDATE incidents
SET summary = left(summary, length(summary) - length(' (confirmed by an immediate re-check)'))
WHERE summary LIKE '% (confirmed by an immediate re-check)';
