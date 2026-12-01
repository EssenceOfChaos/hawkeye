package main

import (
	"bytes"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
)

func TestWarnEmptyCheckDeny(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	warnEmptyCheckDeny(log, nil)
	if out := buf.String(); strings.Count(out, "level=WARN") != 1 || !strings.Contains(out, "CHECK_DENY_OWN and CHECK_DENY_ADDRESSES are empty: TCP port monitors may check HawkEye's own servers") {
		t.Fatalf("empty list: %q", out)
	}
	buf.Reset()
	warnEmptyCheckDeny(log, []netip.Prefix{netip.MustParsePrefix("203.0.113.7/32")})
	if buf.Len() != 0 {
		t.Fatalf("set list logged %q", buf.String())
	}
}
