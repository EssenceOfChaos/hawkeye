package imports

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"hawkeye/internal/notifications"
	"hawkeye/internal/validation"
)

const ownerOnlyDestinations = "Only the organization's owner can add alert destinations."

// destinations creates the alert destinations that move, before the monitors, so each destination's routing tag exists when its monitors are
// made. A destination every moving monitor used alerts for all monitors; one used by only some alerts for a tag, "alerts: <label>", that only
// those monitors carry (decided with the owner on 2026-12-14). A destination that already exists in HawkEye keeps its routing.
func (r *run) destinations(ctx context.Context) {
	usedBy, moving := r.destinationUse()
	var existingEmails map[string]uuid.UUID
	for _, it := range r.p.Items {
		if it.Kind != KindDestination || r.skipped(it) {
			continue
		}
		d := it.Destination
		switch {
		case d == nil:
			r.add(&r.res.Failed, it, nil, "", "There was nothing to create.")
			continue
		case !r.actor.Owner:
			r.add(&r.res.Failed, it, nil, "", ownerOnlyDestinations)
			continue
		}
		if id, ok := r.existing(ctx, "notification_settings", it.Ref); ok {
			r.add(&r.res.Existing, it, &id, "", "")
			r.loadRouting(ctx, it.Ref, id)
			continue
		}

		var st notifications.Setting
		var err error
		if d.Channel == notifications.ChannelEmail {
			if existingEmails == nil {
				existingEmails = r.emailDestinations(ctx)
			}
			address := strings.ToLower(strings.TrimSpace(d.Email))
			if id, ok := existingEmails[address]; ok {
				r.add(&r.res.Existing, it, &id, "", "")
				continue
			}
			st, err = r.s.deps.Destinations.Create(ctx, r.orgID, notifications.Actor{ID: r.actor.ID, Email: r.actor.Email}, address)
			if err == nil && address != strings.ToLower(r.actor.Email) {
				r.res.ToDo = append(r.res.ToDo, fmt.Sprintf("Confirm %s: we sent it a link, and it gets no alerts until it is confirmed.", address))
			}
		} else {
			var signing string
			st, signing, err = r.s.deps.Destinations.CreateURL(ctx, r.orgID, d.Channel, r.secrets[it.Ref], "")
			if err == nil && signing != "" {
				if r.res.WebhookSecrets == nil {
					r.res.WebhookSecrets = map[string]string{}
				}
				r.res.WebhookSecrets[it.Ref] = signing
			}
		}
		if err != nil {
			r.add(&r.res.Failed, it, nil, "", destinationFailure(err))
			continue
		}
		if err := r.markImported(ctx, "notification_settings", st.ID, it.Ref); errors.Is(err, errAlreadyImported) {
			_ = r.s.deps.Destinations.Delete(ctx, r.orgID, st.ID, nil)
			if id, ok := r.existing(ctx, "notification_settings", it.Ref); ok {
				r.add(&r.res.Existing, it, &id, "", "")
				r.loadRouting(ctx, it.Ref, id)
			}
			continue
		}
		r.add(&r.res.Created, it, &st.ID, "", "")
		if len(usedBy[it.Ref]) < moving || moving == 0 {
			r.route(ctx, it, st.ID, d.Label)
		}
	}
}

// destinationUse counts, per destination ref, the monitors that move and alert it, and how many monitors move in all.
func (r *run) destinationUse() (map[string][]string, int) {
	usedBy := map[string][]string{}
	moving := 0
	for _, it := range r.p.Items {
		if it.Kind != KindMonitor || it.Monitor == nil {
			continue
		}
		if _, left := r.left[it.Ref]; left {
			continue
		}
		moving++
		for _, d := range it.Monitor.Destinations {
			usedBy[d] = append(usedBy[d], it.Ref)
		}
	}
	return usedBy, moving
}

// route sends a destination's alerts only for monitors carrying its routing tag. If that can't be set up, the destination keeps alerting for
// every monitor, and the person is told.
func (r *run) route(ctx context.Context, it Item, id uuid.UUID, label string) {
	if strings.TrimSpace(label) == "" {
		label = it.Name
	}
	name := "alerts: " + strings.TrimSpace(label)
	if rs := []rune(name); len(rs) > 40 {
		name = strings.TrimSpace(string(rs[:40]))
	}
	tagID, ok := r.tag(ctx, name)
	if ok {
		if _, err := r.s.deps.Destinations.SetRouting(ctx, r.orgID, id, notifications.ScopeTags, []uuid.UUID{tagID}); err == nil {
			r.routingTags[it.Ref] = tagID
			return
		}
	}
	r.res.ToDo = append(r.res.ToDo, fmt.Sprintf("%s alerts for every monitor: choose its monitors on the Notifications page.", it.Name))
}

// loadRouting finds the routing tag of a destination an earlier apply made, so monitors this apply makes or finds alert it too. A destination
// that alerts for every monitor, or that someone has since routed by several tags, is left as it is.
func (r *run) loadRouting(ctx context.Context, ref string, id uuid.UUID) {
	var tags []uuid.UUID
	err := r.s.pool.QueryRow(ctx, `SELECT coalesce(array_agg(t.tag_id), '{}') FROM notification_settings s
		JOIN notification_setting_tags t ON t.setting_id = s.id
		WHERE s.id = $1 AND s.organization_id = $2 AND s.monitor_scope = 'tags'`, id, r.orgID).Scan(&tags)
	if err == nil && len(tags) == 1 {
		r.routingTags[ref] = tags[0]
	}
}

// emailDestinations are the organization's email destinations by address.
func (r *run) emailDestinations(ctx context.Context) map[string]uuid.UUID {
	out := map[string]uuid.UUID{}
	list, err := r.s.deps.Destinations.List(ctx, r.orgID)
	if err != nil {
		return out
	}
	for _, st := range list {
		if st.Channel == notifications.ChannelEmail {
			out[strings.ToLower(st.Destination)] = st.ID
		}
	}
	return out
}

func destinationFailure(err error) string {
	var bad *validation.Error
	switch {
	case errors.Is(err, notifications.ErrTooMany):
		return fmt.Sprintf("You have %d alert destinations, HawkEye's most.", notifications.MaxSettingsPerOrganization)
	case errors.Is(err, notifications.ErrDuplicate):
		return "This destination is already set up in HawkEye."
	case errors.As(err, &bad):
		return bad.Error()
	}
	return "It couldn't be created."
}
