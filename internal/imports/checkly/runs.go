package checkly

// monthSeconds is a 30-day month, the one Checkly's prices and ours are compared over.
const monthSeconds = 30 * 86400

// interval is how often a check runs, in seconds; 0 when it has no schedule of its own (a heartbeat) or Checkly didn't say.
func (c Check) interval() int {
	switch {
	case c.Frequency == nil:
		return 0
	case *c.Frequency > 0:
		return *c.Frequency * 60
	}
	return max(c.FrequencyOffset, 0)
}

// monthlyRuns is how often a check runs in a month: once per interval, or once per location each time when it runs in parallel. Retries aren't
// counted. A heartbeat, or a check that is switched off, has none.
func monthlyRuns(c Check) int {
	every := c.interval()
	if every == 0 || !c.Activated || c.Type == "HEARTBEAT" {
		return 0
	}
	runs := monthSeconds / every
	if c.RunParallel {
		runs *= max(len(c.Locations)+len(c.PrivateLocations), 1)
	}
	return runs
}
