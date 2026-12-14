package imports

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"hawkeye/internal/maintenance"
	"hawkeye/internal/plans"
	"hawkeye/internal/statuspage"
	"hawkeye/internal/statuspagedomains"
	"hawkeye/internal/validation"
)

// maintenance creates the maintenance windows that move, linked to the monitors that moved with them.
func (r *run) maintenance(ctx context.Context) {
	for _, it := range r.p.Items {
		if it.Kind != KindMaintenance || r.skipped(it) {
			continue
		}
		d := it.Maintenance
		switch {
		case d == nil:
			r.add(&r.res.Failed, it, nil, "", "There was nothing to create.")
			continue
		case !r.actor.Owner:
			r.add(&r.res.Failed, it, nil, "", "Only the organization's owner can add maintenance windows.")
			continue
		}
		if id, ok := r.existing(ctx, "maintenance_windows", it.Ref); ok {
			r.add(&r.res.Existing, it, &id, "", "")
			continue
		}
		in := d.Input
		in.MonitorIDs = r.monitorIDs(d.Monitors)
		if !in.AllMonitors && len(in.MonitorIDs) == 0 {
			r.res.Skipped = append(r.res.Skipped, ResultItem{Ref: it.Ref, Kind: it.Kind, Name: it.Name, Text: "None of its monitors moved."})
			continue
		}
		w, err := r.s.deps.Maintenance.Create(ctx, r.orgID, in)
		if err != nil {
			var limit *plans.LimitError
			if errors.As(err, &limit) {
				r.add(&r.res.Failed, it, nil, ReasonMaintenanceNeedsPlan, "Maintenance windows come with the Pro and Agency plans.")
			} else {
				r.add(&r.res.Failed, it, nil, "", pageFailure(err))
			}
			continue
		}
		if err := r.markImported(ctx, "maintenance_windows", w.ID, it.Ref); errors.Is(err, errAlreadyImported) {
			_ = r.s.deps.Maintenance.Delete(ctx, r.orgID, w.ID)
			if id, ok := r.existing(ctx, "maintenance_windows", it.Ref); ok {
				r.add(&r.res.Existing, it, &id, "", "")
			}
			continue
		}
		r.add(&r.res.Created, it, &w.ID, "", "")
	}
}

// statusPages creates the status pages that move, unpublished so the person checks them first, then claims their own domains.
func (r *run) statusPages(ctx context.Context) {
	for _, it := range r.p.Items {
		if it.Kind != KindStatusPage || r.skipped(it) {
			continue
		}
		d := it.StatusPage
		switch {
		case d == nil:
			r.add(&r.res.Failed, it, nil, "", "There was nothing to create.")
			continue
		case !r.actor.Owner:
			r.add(&r.res.Failed, it, nil, "", "Only the organization's owner can add status pages.")
			continue
		}
		if id, ok := r.existing(ctx, "status_pages", it.Ref); ok {
			r.add(&r.res.Existing, it, &id, "", "")
			continue
		}
		var ids []uuid.UUID
		if d.AllMonitors {
			ids = r.allMonitorIDs()
		} else {
			ids = r.monitorIDs(d.Monitors)
		}
		cfg := statuspage.Config{Title: d.Name, Published: false, Monitors: make([]statuspage.MonitorConfig, 0, len(ids))}
		for _, id := range ids {
			cfg.Monitors = append(cfg.Monitors, statuspage.MonitorConfig{MonitorID: id})
		}
		page, err := r.createPage(ctx, cfg, d.Name)
		if err != nil {
			var limit *plans.LimitError
			if errors.As(err, &limit) {
				r.add(&r.res.Failed, it, nil, ReasonOverStatusPageLimit, "Your plan's status page limit is reached.")
			} else {
				r.add(&r.res.Failed, it, nil, "", pageFailure(err))
			}
			continue
		}
		if err := r.markImported(ctx, "status_pages", page.ID, it.Ref); errors.Is(err, errAlreadyImported) {
			_ = r.s.deps.StatusPages.Delete(ctx, r.orgID, page.ID)
			if id, ok := r.existing(ctx, "status_pages", it.Ref); ok {
				r.add(&r.res.Existing, it, &id, "", "")
			}
			continue
		}
		text := ""
		if d.CustomDomain != "" && r.s.deps.PageDomains != nil {
			if _, err := r.s.deps.PageDomains.Claim(ctx, r.orgID, page.ID, d.CustomDomain); err != nil {
				text = fmt.Sprintf("Its domain %s wasn't added. %s", d.CustomDomain, pageFailure(err))
				if msg := pageFailure(err); msg == couldNotCreate {
					text = fmt.Sprintf("Its domain %s wasn't added; add it in the status page's settings.", d.CustomDomain)
				}
			} else {
				r.res.ToDo = append(r.res.ToDo, fmt.Sprintf("Point %s at %s with a CNAME record.", d.CustomDomain, r.s.deps.PageDomains.Target()))
			}
		}
		r.add(&r.res.Created, it, &page.ID, "", text)
	}
}

// createPage tries the page's name as its address, then name-2, name-3 and so on, up to 20 tries.
func (r *run) createPage(ctx context.Context, cfg statuspage.Config, name string) (*statuspage.Config, error) {
	base := slugFor(name)
	var err error
	for i := 1; i <= 20; i++ {
		cfg.Slug = base
		if i > 1 {
			suffix := fmt.Sprintf("-%d", i)
			cfg.Slug = strings.TrimRight(base[:min(len(base), 40-len(suffix))], "-") + suffix
		}
		var page *statuspage.Config
		page, err = r.s.deps.StatusPages.Create(ctx, r.orgID, cfg)
		if !errors.Is(err, statuspage.ErrSlugTaken) {
			return page, err
		}
	}
	return nil, err
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugFor is a status page address from its name: lowercase letters, numbers and hyphens, 3 to 40 characters.
func slugFor(name string) string {
	s := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	if len(s) < 3 {
		return "status"
	}
	return s
}

// monitorIDs are the HawkEye monitors that the given refs became, in order; refs that didn't move are dropped.
func (r *run) monitorIDs(refs []string) []uuid.UUID {
	ids := []uuid.UUID{}
	for _, ref := range refs {
		if id, ok := r.created[ref]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// allMonitorIDs are every monitor this import made or found, in preview order.
func (r *run) allMonitorIDs() []uuid.UUID {
	var refs []string
	for _, it := range r.p.Items {
		if it.Kind == KindMonitor {
			refs = append(refs, it.Ref)
		}
	}
	return r.monitorIDs(refs)
}

// pageFailure explains why a maintenance window, status page or custom domain wasn't made, in words for the person: validation messages and
// the services' known refusals, and never an internal error's text.
func pageFailure(err error) string {
	var bad *validation.Error
	switch {
	case errors.As(err, &bad):
		return bad.Error()
	case errors.Is(err, maintenance.ErrTooMany):
		return fmt.Sprintf("You have %d maintenance windows, HawkEye's most.", maintenance.MaxWindowsPerOrganization)
	case errors.Is(err, statuspagedomains.ErrHostnameInUse):
		return "This domain is already in use by another HawkEye status page."
	case errors.Is(err, statuspagedomains.ErrHostnameOnOtherPage):
		return "This domain is already set on another of your status pages."
	}
	return couldNotCreate
}

const couldNotCreate = "It couldn't be created."
