-- Puts the packed results back as rows first, so going down loses no history. finished_at was not kept: it becomes checked_at plus the response time.
INSERT INTO check_results (id, monitor_id, checked_at, finished_at, success, http_status_code, response_time_ms, error_category, error_summary,
        in_maintenance, region, steps, trace_id, recheck, dns_ms, connect_ms, tls_ms, wait_ms, redirects)
    OVERRIDING SYSTEM VALUE
    SELECT x.id, p.monitor_id, t.at, t.at + COALESCE(x.ms, 0) * interval '1 millisecond', COALESCE(x.flag, 0) & 1 = 0, x.code, x.ms, x.category, x.summary,
        COALESCE(x.flag, 0) & 2 <> 0, p.region, x.steps, replace(x.trace::text, '-', ''), COALESCE(x.flag, 0) & 4 <> 0, x.dns, x.connect, x.tls, x.wait, x.redirects
    FROM check_results_packed p
        CROSS JOIN LATERAL unnest(p.ids, p.at_ms, p.at_us, p.flags, p.codes, p.ms, p.categories, p.summaries, p.steps, p.trace_ids, p.dns_ms, p.connect_ms,
            p.tls_ms, p.wait_ms, p.redirects) AS x (id, at_ms, at_us, flag, code, ms, category, summary, steps, trace, dns, connect, tls, wait, redirects)
        CROSS JOIN LATERAL (SELECT p.day::timestamp AT TIME ZONE 'UTC' + x.at_ms * interval '1 millisecond' + x.at_us * interval '1 microsecond' AS at) t;
DROP TABLE check_results_packed;
