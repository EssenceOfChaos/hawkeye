// Package checkspec is a monitor's check ready to run, and running it: what HawkEye's workers do after loading a monitor (internal/runcheck),
// and what a private location's agent does with a check it is sent (internal/agent). It depends on the check engine only, never on the
// database.
package checkspec

import (
	"context"
	"errors"

	"hawkeye/internal/checks"
)

// ErrWorkerOnly means the spec is a TCP check and the checker has no TCP support: only checkers built for it open TCP connections.
var ErrWorkerOnly = errors.New("TCP monitors are checked by the worker only")

// Spec is one monitor's check, loaded and ready to run: exactly one of its targets is set. It holds the monitor's opened credentials, so it
// is never stored or logged. It travels as JSON to private location agents (internal/agentapi), which run it with Execute (this package has no database code, so the agent carries none).
type Spec struct {
	Kind     string            `json:"kind"` // KindHTTP, KindWorkflow, KindTCP or KindDNS
	HTTP     *checks.Target    `json:"http,omitempty"`
	Workflow *checks.Workflow  `json:"workflow,omitempty"`
	TCP      *checks.TCPTarget `json:"tcp,omitempty"`
	DNS      *checks.DNSTarget `json:"dns,omitempty"`
}

// The kinds of check a Spec holds. They are also the capabilities an agent lists.
const (
	KindHTTP     = "http"
	KindWorkflow = "workflow"
	KindTCP      = "tcp"
	KindDNS      = "dns"
)

// ErrBadSpec means a Spec names no target for its kind (only possible for one that came over the network).
var ErrBadSpec = errors.New("check spec is incomplete")

// Execute runs a loaded check. TCP checks need a Checker with TCP support (checks.Checker.WithTCP): ErrWorkerOnly otherwise.
func Execute(ctx context.Context, checker *checks.Checker, spec Spec) (checks.Result, error) {
	switch {
	case spec.Kind == KindTCP && spec.TCP != nil:
		if !checker.TCPEnabled() {
			return checks.Result{}, ErrWorkerOnly
		}
		return checker.CheckTCP(ctx, *spec.TCP)
	case spec.Kind == KindWorkflow && spec.Workflow != nil:
		return checker.RunWorkflow(ctx, *spec.Workflow)
	case spec.Kind == KindDNS && spec.DNS != nil:
		return checker.CheckDNS(ctx, *spec.DNS)
	case spec.Kind == KindHTTP && spec.HTTP != nil:
		return checker.Check(ctx, *spec.HTTP)
	}
	return checks.Result{}, ErrBadSpec
}
