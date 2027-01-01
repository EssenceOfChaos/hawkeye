package imports

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/validation"
)

// monitors creates each monitor that moves, with its tags and credentials, unless one was already imported from the same ref.
func (r *run) monitors(ctx context.Context) {
	for _, it := range r.p.Items {
		if it.Kind != KindMonitor || r.skipped(it) {
			continue
		}
		if it.Monitor == nil {
			r.add(&r.res.Failed, it, nil, "", "There was nothing to create.")
			continue
		}
		if id, ok := r.existing(ctx, "monitors", it.Ref); ok {
			r.add(&r.res.Existing, it, &id, "", "")
			r.addRouting(ctx, it, id)
			continue
		}
		in := it.Monitor.Input
		in.Paused = it.Paused // CreateInput.Paused isn't in JSON, so the stored preview carries it on the item
		if r.slowed(it.Ref) {
			usual := monitors.MinWriteIntervalSeconds
			in.CheckIntervalSeconds, in.RepeatSafe = &usual, nil
		}
		in.TagIDs = r.monitorTags(ctx, it)
		if it.Monitor.HasSecret && in.Auth != nil {
			if v, ok := r.secrets[it.Ref]; ok {
				auth := *in.Auth
				auth.Secret = &v
				in.Auth = &auth
			}
		}
		m, err := r.s.deps.Monitors.Create(ctx, r.orgID, in)
		if err != nil {
			reason, text := monitorFailure(err)
			r.add(&r.res.Failed, it, nil, reason, text)
			continue
		}
		if err := r.markImported(ctx, "monitors", m.ID, it.Ref); errors.Is(err, errAlreadyImported) {
			// Another apply of the same account made it a moment ago: keep that one.
			_ = r.s.deps.Monitors.Delete(ctx, r.orgID, m.ID)
			if id, ok := r.existing(ctx, "monitors", it.Ref); ok {
				r.add(&r.res.Existing, it, &id, "", "")
			}
			continue
		}
		r.add(&r.res.Created, it, &m.ID, "", "")
		if it.Monitor.ToDo != "" {
			r.res.ToDo = append(r.res.ToDo, it.Name+": "+it.Monitor.ToDo)
		}
		if m.Heartbeat != nil && m.Heartbeat.PingToken != "" {
			r.res.ToDo = append(r.res.ToDo, fmt.Sprintf("%s: point the job at %s/ping/%s, then resume the monitor (it was made paused so it wouldn't alert first).", m.Name,
				strings.TrimSuffix(r.s.deps.AppBaseURL, "/"), m.Heartbeat.PingToken))
		}
	}
}

// addRouting gives a monitor an earlier apply made the routing tags of the destinations it alerts, so a destination made now (or found)
// alerts for it. Tags it already has are kept; if they would pass HawkEye's 10 a monitor, the person is told.
func (r *run) addRouting(ctx context.Context, it Item, id uuid.UUID) {
	var tags []uuid.UUID
	for _, d := range it.Monitor.Destinations {
		if t, ok := r.routingTags[d]; ok && !containsID(tags, t) {
			tags = append(tags, t)
		}
	}
	if len(tags) == 0 {
		return
	}
	if _, err := r.s.deps.Monitors.Bulk(ctx, r.orgID, monitors.BulkInput{MonitorIDs: []uuid.UUID{id}, Action: monitors.BulkAddTags, TagIDs: tags}); err != nil {
		r.res.ToDo = append(r.res.ToDo, fmt.Sprintf("%s: add its alert tags on the monitor, so its alert destinations reach it.", it.Name))
	}
}

// monitorTags are the import tag, the routing tags of the destinations it alerts, then its own tags, up to HawkEye's 10 a monitor.
func (r *run) monitorTags(ctx context.Context, it Item) []uuid.UUID {
	ids := []uuid.UUID{}
	addID := func(id uuid.UUID) {
		if len(ids) < monitors.MaxTagsPerMonitor && !containsID(ids, id) {
			ids = append(ids, id)
		}
	}
	if id, ok := r.tag(ctx, importTag(r.p.Source)); ok {
		addID(id)
	}
	for _, d := range it.Monitor.Destinations {
		if id, ok := r.routingTags[d]; ok {
			addID(id)
		}
	}
	var dropped []string
	for _, name := range it.Monitor.Tags {
		id, ok := r.tag(ctx, name)
		switch {
		case !ok || containsID(ids, id):
		case len(ids) < monitors.MaxTagsPerMonitor:
			ids = append(ids, id)
		default:
			dropped = append(dropped, name)
		}
	}
	if len(dropped) > 0 {
		r.res.ToDo = append(r.res.ToDo, fmt.Sprintf("%s: HawkEye takes up to %d tags a monitor, so %s weren't added.", it.Name,
			monitors.MaxTagsPerMonitor, strings.Join(dropped, ", ")))
	}
	return ids
}

func containsID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// monitorFailure says why a monitor wasn't created, in the person's terms.
func monitorFailure(err error) (Reason, string) {
	var limit *plans.LimitError
	var bad *validation.Error
	switch {
	case errors.As(err, &limit) && limit.Kind == plans.LimitCheckRate:
		return "", limit.Message()
	case errors.As(err, &limit):
		return ReasonOverMonitorLimit, "Your plan's monitor limit is reached."
	case errors.As(err, &bad):
		if msg, ok := bad.Fields["url"]; ok {
			return ReasonURLRefused, "Its address " + msg + "."
		}
		return "", bad.Error()
	}
	return "", "It couldn't be created."
}
