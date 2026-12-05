package incidents

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/notifications"
)

// Related outages are the organization's other outages that share a cause key with an incident and started near it
// (docs/plan-shared-cause-grouping.md, step 4): open or resolved, so the incident page still shows them afterward.

// RelatedWindow is how far apart two outages can start and still be related.
const RelatedWindow = 30 * time.Minute

// MaxRelated is the most related outages returned for one incident.
const MaxRelated = 50

// relatedFrom is the related outages of the incident whose id is the parameter $1, in organization $2: one row per shared key (k2.key) and
// outage (i2, with its monitor m2). List counts them and Related lists them, from the same rows, so the count always matches the list.
const relatedFrom = `incident_cause_keys k1
	JOIN incident_cause_keys k2 ON k2.organization_id = k1.organization_id AND k2.key = k1.key AND k2.incident_id <> k1.incident_id
		AND k2.started_at BETWEEN k1.started_at - interval '30 minutes' AND k1.started_at + interval '30 minutes'
	JOIN incidents i2 ON i2.id = k2.incident_id
	JOIN monitors m2 ON m2.id = i2.monitor_id AND m2.organization_id = k1.organization_id AND m2.deleted_at IS NULL`

// RelatedGroup is the related outages that share one key: each outage appears once, under the strongest key it shares.
type RelatedGroup struct {
	Key       string            `json:"key"`    // such as "ip:203.0.113.7"
	Kind      string            `json:"kind"`   // server, network, domain, provider_answer, provider or failure
	Shared    string            `json:"shared"` // what they have in common, for people: "On the same server (203.0.113.7)"
	Incidents []RelatedIncident `json:"incidents"`
}

// RelatedIncident is one related outage.
type RelatedIncident struct {
	ID          uuid.UUID  `json:"id"`
	MonitorID   uuid.UUID  `json:"monitor_id"`
	MonitorName string     `json:"monitor_name"`
	StartedAt   time.Time  `json:"started_at"`
	ResolvedAt  *time.Time `json:"resolved_at"`
	Status      string     `json:"status"`
}

// Related returns an incident's related outages, strongest shared key first and each group oldest first, at most MaxRelated in all. The caller
// has already checked that the incident is the organization's; the query keeps to the organization anyway.
func Related(ctx context.Context, db interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, orgID, incidentID uuid.UUID) ([]RelatedGroup, error) {
	rows, err := db.Query(ctx, `SELECT k2.key, i2.id, i2.monitor_id, m2.name, i2.started_at, i2.resolved_at, i2.status FROM `+relatedFrom+`
		WHERE k1.incident_id = $1 AND k1.organization_id = $2`, incidentID, orgID)
	if err != nil {
		return nil, err
	}
	best := map[uuid.UUID]string{} // each outage's strongest shared key
	found := map[uuid.UUID]RelatedIncident{}
	var key string
	var r RelatedIncident
	if _, err := pgx.ForEachRow(rows, []any{&key, &r.ID, &r.MonitorID, &r.MonitorName, &r.StartedAt, &r.ResolvedAt, &r.Status}, func() error {
		if notifications.CauseRank(key) < 0 {
			return nil
		}
		if k, ok := best[r.ID]; !ok || notifications.CauseRank(key) < notifications.CauseRank(k) || notifications.CauseRank(key) == notifications.CauseRank(k) && key < k {
			best[r.ID] = key
		}
		found[r.ID] = r
		return nil
	}); err != nil {
		return nil, err
	}
	byKey := map[string][]RelatedIncident{}
	for id, k := range best {
		byKey[k] = append(byKey[k], found[id])
	}
	groups := make([]RelatedGroup, 0, len(byKey))
	for k, list := range byKey {
		slices.SortFunc(list, func(a, b RelatedIncident) int {
			return cmp.Or(a.StartedAt.Compare(b.StartedAt), cmp.Compare(a.MonitorName, b.MonitorName), cmp.Compare(a.ID.String(), b.ID.String()))
		})
		groups = append(groups, RelatedGroup{Key: k, Kind: notifications.CauseKind(k), Shared: notifications.DescribeShared(k), Incidents: list})
	}
	slices.SortFunc(groups, func(a, b RelatedGroup) int {
		return cmp.Or(cmp.Compare(notifications.CauseRank(a.Key), notifications.CauseRank(b.Key)), cmp.Compare(len(b.Incidents), len(a.Incidents)), cmp.Compare(a.Key, b.Key))
	})
	// At most MaxRelated outages, keeping the strongest groups whole first.
	left := MaxRelated
	for i := range groups {
		if len(groups[i].Incidents) > left {
			groups[i].Incidents = groups[i].Incidents[:left]
		}
		left -= len(groups[i].Incidents)
		if left == 0 {
			groups = groups[:i+1]
			break
		}
	}
	return groups, nil
}
