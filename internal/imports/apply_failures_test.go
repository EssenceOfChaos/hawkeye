package imports

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"hawkeye/internal/maintenance"
	"hawkeye/internal/statuspagedomains"
	"hawkeye/internal/validation"
)

func TestPageFailureNeverShowsInternalText(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{validation.New("title", "is too long"), validation.New("title", "is too long").Error()},
		{fmt.Errorf("create: %w", maintenance.ErrTooMany), "You have 50 maintenance windows, HawkEye's most."},
		{statuspagedomains.ErrHostnameInUse, "This domain is already in use by another HawkEye status page."},
		{statuspagedomains.ErrHostnameOnOtherPage, "This domain is already set on another of your status pages."},
		{context.DeadlineExceeded, "It couldn't be created."},
		{errors.New("statuspage: insert page: conn closed"), "It couldn't be created."},
	} {
		if got := pageFailure(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
}
