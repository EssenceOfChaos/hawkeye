package otlpexport

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/checks"
	"hawkeye/internal/plans"
)

// MaxQueuedPerOrg bounds how many checks wait to be sent for one organization; spans past it are dropped, so an endpoint that stays down can't
// grow the queue without limit.
const MaxQueuedPerOrg = 10000

// Queued is what Enqueue did.
type Queued int

const (
	NotExported Queued = iota // no trace context, no export set up or turned on, or the plan doesn't include it
	Added
	DroppedFull // the organization's queue is full
)

// Enqueue adds a recorded check's spans to the queue, in one statement that writes nothing unless the monitor has trace context on, the
// organization's export is on and its plan includes it. Called by workers after the result is recorded; a failure here must never fail the check.
func Enqueue(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, monitorID uuid.UUID, r checks.Result) (Queued, error) {
	c, ok := fromResult(monitorID.String(), r)
	if !ok {
		return NotExported, nil
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return NotExported, err
	}
	var full *bool
	var added int
	err = db.QueryRow(ctx, `WITH ok AS (
			SELECT m.organization_id, m.name, m.method, m.url,
				EXISTS (SELECT 1 FROM otlp_span_queue q WHERE q.organization_id = m.organization_id OFFSET $3 - 1 LIMIT 1) AS at_cap
			FROM monitors m JOIN otlp_exports e ON e.organization_id = m.organization_id AND e.enabled
			WHERE m.id = $1 AND m.trace_context AND m.deleted_at IS NULL AND `+plans.OTLPExportEnabledSQL("m.organization_id", "$4", "$5")+`),
		ins AS (
			INSERT INTO otlp_span_queue (organization_id, spans)
			-- The monitor's address without its query string, which may hold a key.
			SELECT organization_id, $2::jsonb || jsonb_build_object('monitor_name', name, 'method', method, 'url', split_part(split_part(url, '#', 1), '?', 1)) FROM ok WHERE NOT at_cap
			RETURNING 1)
		SELECT (SELECT at_cap FROM ok), (SELECT count(*) FROM ins)`,
		monitorID, raw, MaxQueuedPerOrg, plans.PaidAccessStatuses(), plans.FreeCode).Scan(&full, &added)
	switch {
	case err != nil:
		return NotExported, err
	case added > 0:
		return Added, nil
	case full != nil && *full:
		return DroppedFull, nil
	}
	return NotExported, nil
}
