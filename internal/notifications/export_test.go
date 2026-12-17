package notifications

import (
	"time"

	"golang.org/x/time/rate"
)

// WithNtfyBurst lets tests use up the ntfy.sh pacing quickly: a burst of n, then one turn an hour.
func (d *Dispatcher) WithNtfyBurst(n int) *Dispatcher {
	d.ntfy = &ntfyPacer{lim: rate.NewLimiter(rate.Every(time.Hour), n)}
	return d
}
