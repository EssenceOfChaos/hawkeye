package incidentanalysis

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/incidents"
)

// DNSChangeWindow is how long before an outage a DNS change may have been detected and still be sent, unless it is still open
// (docs/plan-richer-ai-analysis.md, step 2).
const DNSChangeWindow = 24 * time.Hour

// addressRecords are the record types whose change can move a website: they say where its name points.
var addressRecords = []string{"A", "AAAA", "CNAME"}

// DNSChange is a change of a DNS record of the same registrable domain as the outage's monitor, seen by one of the organization's DNS
// monitors. Only the record type, timing and status are sent: the before and after values are addresses or host names.
type DNSChange struct {
	RecordType      string `json:"record_type"`
	DetectedMinutes int    `json:"detected_minutes_before_outage"` // whole minutes, rounded to the nearest
	Status          string `json:"status"`                         // open, accepted or reverted, as of when the outage started
}

// ChangeRecord is a DNS change as stored, with the host of the monitor that saw it, for DNSChangeFrom.
type ChangeRecord struct {
	Host       string // the DNS monitor's host name (never sent)
	RecordType string
	DetectedAt time.Time
	Status     string     // open, accepted or reverted, now
	ClosedAt   *time.Time // when it was accepted or reverted
}

// DNSChangeFrom picks the change most likely to explain an outage of a monitor on domain that started at started: one on the same registrable
// domain, detected before the outage, within DNSChangeWindow or still open then. An address record (A, AAAA, CNAME) wins over other types, and
// then the most recent. It is nil when domain is empty or nothing matches.
func DNSChangeFrom(changes []ChangeRecord, domain string, started time.Time) *DNSChange {
	if domain == "" {
		return nil
	}
	at := started.Add(changeSlack)
	var best *ChangeRecord
	var bestStatus string
	for i := range changes {
		c := &changes[i]
		if c.DetectedAt.After(at) || incidents.RegistrableDomain(c.Host) != domain {
			continue
		}
		// The status when the outage started: one accepted afterward was still open then.
		status := c.Status
		if c.ClosedAt == nil || c.ClosedAt.After(at) {
			status = "open"
		}
		if status != "open" && started.Sub(c.DetectedAt) > DNSChangeWindow {
			continue
		}
		if best != nil {
			cAddr, bAddr := slices.Contains(addressRecords, c.RecordType), slices.Contains(addressRecords, best.RecordType)
			if bAddr && !cAddr || bAddr == cAddr && !c.DetectedAt.After(best.DetectedAt) {
				continue
			}
		}
		best, bestStatus = c, status
	}
	if best == nil {
		return nil
	}
	mins := int(max(0, started.Sub(best.DetectedAt)+30*time.Second) / time.Minute)
	return &DNSChange{RecordType: best.RecordType, DetectedMinutes: mins, Status: bestStatus}
}

// outageDomain is the registrable domain of the incident's monitor, as its cause keys recorded it (a workflow's failing step), or from the
// monitor's address for an incident older than cause keys.
func outageDomain(ctx context.Context, pool *pgxpool.Pool, incidentID uuid.UUID, monitorURL string) (string, error) {
	var d *string
	if err := pool.QueryRow(ctx, `SELECT (SELECT substr(key, 8) FROM incident_cause_keys WHERE incident_id = $1 AND key LIKE 'domain:%' LIMIT 1)`,
		incidentID).Scan(&d); err != nil {
		return "", err
	}
	if d != nil {
		return *d, nil
	}
	return incidents.RegistrableDomain(monitorURL), nil
}

// loadDNSChanges reads the changes the organization's DNS monitors detected by at that may still matter: open then, or detected within
// DNSChangeWindow before it.
func loadDNSChanges(ctx context.Context, pool *pgxpool.Pool, orgID uuid.UUID, at time.Time) ([]ChangeRecord, error) {
	rows, err := pool.Query(ctx, `SELECT m.url, c.record_type, c.detected_at, c.status, c.closed_at
		FROM dns_changes c JOIN monitors m ON m.id = c.monitor_id
		WHERE m.organization_id = $1 AND m.deleted_at IS NULL AND c.detected_at <= $2
		  AND (c.detected_at > $2 - $3::interval OR c.closed_at IS NULL OR c.closed_at > $2)`, orgID, at, DNSChangeWindow)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChangeRecord
	for rows.Next() {
		var c ChangeRecord
		if err := rows.Scan(&c.Host, &c.RecordType, &c.DetectedAt, &c.Status, &c.ClosedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
