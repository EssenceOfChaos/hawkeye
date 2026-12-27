package checkly

import (
	"fmt"
	"slices"
	"strings"

	"hawkeye/internal/imports"
)

// HawkEye's regions as the table below names them. The primary's code is configuration, so it has a stand-in here.
const (
	inNewYork    = "(primary)"
	inAmsterdam  = "eu-central"
	inLosAngeles = "us-west"
	nowhereNear  = ""
)

// locations are Checkly's own locations (AWS regions) and the HawkEye region that takes each one's place: the one closest by distance, when it
// is on the same continent and within about 1,500 km. Nothing else is within 4,500 km of a HawkEye region, which is another network's view of
// a site, so those have none and the preview says so.
var locations = map[string]struct{ name, near string }{
	"us-east-1":      {"N. Virginia", inNewYork},
	"us-east-2":      {"Ohio", inNewYork},
	"ca-central-1":   {"Montreal", inNewYork},
	"us-west-1":      {"N. California", inLosAngeles},
	"us-west-2":      {"Oregon", inLosAngeles},
	"eu-west-1":      {"Ireland", inAmsterdam},
	"eu-west-2":      {"London", inAmsterdam},
	"eu-west-3":      {"Paris", inAmsterdam},
	"eu-central-1":   {"Frankfurt", inAmsterdam},
	"eu-north-1":     {"Stockholm", inAmsterdam},
	"eu-south-1":     {"Milan", inAmsterdam},
	"sa-east-1":      {"São Paulo", nowhereNear},
	"me-south-1":     {"Bahrain", nowhereNear},
	"af-south-1":     {"Cape Town", nowhereNear},
	"ap-south-1":     {"Mumbai", nowhereNear},
	"ap-east-1":      {"Hong Kong", nowhereNear},
	"ap-southeast-1": {"Singapore", nowhereNear},
	"ap-southeast-2": {"Sydney", nowhereNear},
	"ap-southeast-3": {"Jakarta", nowhereNear},
	"ap-northeast-1": {"Tokyo", nowhereNear},
	"ap-northeast-2": {"Seoul", nowhereNear},
	"ap-northeast-3": {"Osaka", nowhereNear},
}

// regions are the server's regions nearest to a check's locations, in the check's order, up to the plan's number. nil is the primary region
// alone, which is what a monitor without regions runs from.
func (m *mapper) regions(from []string) ([]string, []imports.Change) {
	primary := ""
	if len(m.t.Regions) > 0 {
		primary = m.t.Regions[0]
	}
	var out, far []string
	taken := map[string][]string{} // region -> the locations it takes the place of
	for _, code := range from {
		l, known := locations[code]
		if !known {
			l.name = code
		}
		region := l.near
		switch {
		case l.near == inNewYork:
			region = primary
		case !slices.Contains(m.t.Regions, l.near): // none near, or one this server doesn't have
			far = append(far, l.name)
			continue
		}
		if !slices.Contains(out, region) {
			out = append(out, region)
		}
		if !slices.Contains(taken[region], l.name) {
			taken[region] = append(taken[region], l.name)
		}
	}
	var changes []imports.Change
	if len(far) > 0 {
		changes = append(changes, imports.Change{Reason: imports.ReasonLocationFar,
			Text: fmt.Sprintf("HawkEye has no location near %s, so it isn't checked from there.", strings.Join(far, ", "))})
	}
	if limit := max(m.t.Plan.MaxRegions, 1); len(out) > limit { // before the notes below, which describe only the ones kept
		changes = append(changes, imports.Change{
			Text: fmt.Sprintf("Checked from %s, the most your plan has, not %d.", plural(limit, "location"), len(out))})
		out = out[:limit]
	}
	for _, region := range out {
		if names := taken[region]; len(names) > 1 {
			changes = append(changes, imports.Change{
				Text: fmt.Sprintf("HawkEye checks it from one location in place of %s, the nearest it has.", and(names))})
		}
	}
	if len(out) == 0 || len(out) == 1 && out[0] == primary {
		return nil, changes
	}
	return out, changes
}
