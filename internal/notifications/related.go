package notifications

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RelatedOutages are the organization's other open outages that share a cause key with a single outage alert's, for its "also offline" line
// (docs/plan-shared-cause-grouping.md, step 3). Only monitors the same destination is routed to are named: one client's channel never learns the
// name of another client's monitor.
type RelatedOutages struct {
	Key   string   // the shared cause key, the strongest one any related outage shares
	Names []string // the first relatedListed monitors' names, oldest outage first
	Total int      // how many outages share it
}

// How many related monitors the line names; the rest are counted.
const relatedListed = 5

// relatedWindow bounds how far back related outages' keys are looked up: an outage open longer than this is not looked for.
const relatedWindow = 7 * 24 * time.Hour

// Line is the alert's "also offline" sentence.
func (r RelatedOutages) Line() string {
	names := make([]string, len(r.Names))
	for i, n := range r.Names {
		names[i] = clean(n)
	}
	list := strings.Join(names, ", ")
	switch more := r.Total - len(names); {
	case more > 0:
		list += " and " + strconv.Itoa(more) + " more"
	case len(names) > 1:
		list = strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
	s := SharedCause{Key: r.Key, Kind: causeKind(r.Key)}
	switch s.Kind {
	case causeServer:
		return "Also offline on the same server (" + s.value() + "): " + list + "."
	case causeNetwork:
		return "Also offline on the same network (" + s.value() + "): " + list + "."
	case causeDomain:
		return "Also offline on " + s.value() + ": " + list + "."
	case causeProviderAnswer:
		name, answer := s.provider()
		if answer == "no-answer" {
			return name + " is also not answering for " + list + "."
		}
		return name + " is also answering " + answer + " for " + list + "."
	case causeProvider:
		name, _ := s.provider()
		return "Also offline and served by " + name + ": " + list + "."
	case causeFailure:
		return map[string]string{"dns": "Also failing their DNS lookups", "connect": "Also refusing or dropping connections",
			"tls": "Also failing the TLS handshake", "timeout": "Also timing out"}[s.value()] + ": " + list + "."
	}
	return ""
}

// relatedLine is a single outage alert's "also offline" line, or "".
func relatedLine(a Alert) string {
	if a.Event != EventOutage || a.Related == nil || len(a.Group) > 0 {
		return ""
	}
	return a.Related.Line()
}

// withRelated adds the "also offline" line to an outage email.
func withRelated(p []string, a Alert) []string {
	if l := relatedLine(a); l != "" {
		return append(p, l)
	}
	return p
}

// loadRelated finds the related outages of an outage alert to one destination. The monitors named are those the destination would get alerts for:
// all of them when its scope is "all", those carrying one of its tags otherwise, and all of them for a team member's own address, which can see every
// monitor in the app anyway (and is where routing falls back to).
func loadRelated(ctx context.Context, tx pgx.Tx, incidentID, settingID uuid.UUID) (*RelatedOutages, error) {
	rows, err := tx.Query(ctx, `SELECT k2.key, m.name FROM incident_cause_keys k1
		JOIN incident_cause_keys k2 ON k2.organization_id = k1.organization_id AND k2.key = k1.key AND k2.incident_id <> k1.incident_id
			AND k2.started_at >= now() - $3::interval
		JOIN incidents i2 ON i2.id = k2.incident_id AND i2.status = 'open'
		JOIN monitors m ON m.id = i2.monitor_id AND m.deleted_at IS NULL
		JOIN notification_settings s ON s.id = $2
		WHERE k1.incident_id = $1 AND (s.monitor_scope = 'all'
			OR EXISTS (SELECT 1 FROM notification_setting_tags nt JOIN monitor_tags mt ON mt.tag_id = nt.tag_id WHERE nt.setting_id = s.id AND mt.monitor_id = m.id)
			OR s.channel = 'email' AND EXISTS (SELECT 1 FROM organization_members om WHERE om.organization_id = s.organization_id AND om.user_id = s.user_id))
		ORDER BY i2.started_at, m.name`, incidentID, settingID, relatedWindow)
	if err != nil {
		return nil, err
	}
	byKey := map[string][]string{}
	var key, name string
	if _, err := pgx.ForEachRow(rows, []any{&key, &name}, func() error {
		byKey[key] = append(byKey[key], name)
		return nil
	}); err != nil {
		return nil, err
	}
	var best *RelatedOutages
	rank := func(k string) int { return slices.Index(causeStrength, causeKind(k)) }
	for k, names := range byKey {
		if rank(k) < 0 {
			continue
		}
		if best == nil || rank(k) < rank(best.Key) || rank(k) == rank(best.Key) && (len(names) > best.Total || len(names) == best.Total && k < best.Key) {
			best = &RelatedOutages{Key: k, Names: names[:min(len(names), relatedListed)], Total: len(names)}
		}
	}
	return best, nil
}
