// Package jobs runs HawkEye's background work: loops that repeat a step until shutdown.
//
// Every loop survives a panicking step. Without that, one monitor's unexpected response or one malformed row would take down the whole process, and
// with it every other check and alert. A panic is logged with its stack and reported like any other failure, and the loop carries on after its usual wait.
// Failures are logged and reported the same way in every loop, so none of them can fail quietly.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"time"

	"hawkeye/internal/errtrack"
)

// Step does one unit of a loop's work. more reports that work is left over (a full batch, a claimed job), so the loop runs again after Busy instead
// of a full Interval. A step that fails is never treated as having more to do.
type Step func(ctx context.Context) (more bool, err error)

// Loop repeats a Step until its context is canceled.
type Loop struct {
	Name     string        // the component, for logs and error reports, such as "rollups"
	Interval time.Duration // from the start of one step to the start of the next, when there is nothing more to do
	Jitter   float64       // adds up to this fraction of Interval, at random, so instances started together drift apart
	Busy     time.Duration // the pause after a step that has more to do (0: none)
	Log      *slog.Logger
	Reporter errtrack.Reporter // nil: failures are only logged
	// Expected marks failures as routine, such as a third-party service being unreachable for a while: they are logged as warnings and not reported.
	// Panics are always reported.
	Expected bool
}

// Run calls step straight away and then again after each wait, until ctx is canceled. It returns once ctx is canceled and the current step has returned.
// An error returned while ctx is being canceled is shutdown, not failure, and is ignored.
func (l Loop) Run(ctx context.Context, step Step) {
	for ctx.Err() == nil {
		start := time.Now()
		more, err := l.safeStep(ctx, step)
		if err != nil {
			more = false
			l.failed(ctx, err)
		}
		wait := l.Busy
		if !more {
			wait = l.Interval - time.Since(start)
			if l.Jitter > 0 {
				wait += time.Duration(rand.Float64() * l.Jitter * float64(l.Interval))
			}
		}
		if wait <= 0 {
			continue
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
		case <-t.C:
		}
	}
}

// Every runs fn every interval until ctx is canceled, for loops that never have more to do straight away.
func (l Loop) Every(ctx context.Context, fn func(ctx context.Context) error) {
	l.Run(ctx, func(ctx context.Context) (bool, error) { return false, fn(ctx) })
}

func (l Loop) safeStep(ctx context.Context, step Step) (more bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			more, err = false, Recovered(p)
		}
	}()
	return step(ctx)
}

func (l Loop) failed(ctx context.Context, err error) {
	if pe := (*PanicError)(nil); errors.As(err, &pe) {
		l.logger().ErrorContext(ctx, l.Name+" panicked", "panic", fmt.Sprint(pe.Value), "stack", string(pe.Stack))
		l.report(ctx, err, "true")
		return
	}
	if ctx.Err() != nil {
		return
	}
	if l.Expected {
		l.logger().WarnContext(ctx, l.Name+" failed", "error", err)
		return
	}
	l.logger().ErrorContext(ctx, l.Name+" failed", "error", err)
	l.report(ctx, err, "")
}

func (l Loop) report(ctx context.Context, err error, panicked string) {
	if l.Reporter == nil {
		return
	}
	fields := map[string]string{"component": l.Name}
	if panicked != "" {
		fields["panic"] = panicked
	}
	l.Reporter.Capture(ctx, err, fields)
}

func (l Loop) logger() *slog.Logger {
	if l.Log == nil {
		return slog.Default()
	}
	return l.Log
}

// PanicError is a panic turned into an error, with the stack of the goroutine that panicked.
type PanicError struct {
	Value any
	Stack []byte
}

func (e *PanicError) Error() string { return fmt.Sprintf("panic: %v", e.Value) }

// Unwrap returns the panic's value when it was an error (such as a runtime error), so errors.Is and errors.As see it.
func (e *PanicError) Unwrap() error {
	err, _ := e.Value.(error)
	return err
}

// Recovered turns a value from recover() into a *PanicError carrying the current stack. Call it in the deferred function that recovered, so the
// stack still shows where the panic happened.
func Recovered(p any) error {
	return &PanicError{Value: p, Stack: debug.Stack()}
}

// Go runs fn in a new goroutine that cannot crash the process: a panic is logged and reported under name, and the goroutine ends. Use it for work
// that runs once (such as setup that retries until it succeeds); use a Loop for work that repeats.
func Go(ctx context.Context, name string, log *slog.Logger, rep errtrack.Reporter, fn func()) {
	go func() {
		defer func() {
			if p := recover(); p != nil {
				Loop{Name: name, Log: log, Reporter: rep}.failed(ctx, Recovered(p))
			}
		}()
		fn()
	}()
}
