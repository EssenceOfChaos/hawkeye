package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type captured struct {
	err    error
	fields map[string]string
}

type fakeReporter struct {
	mu  sync.Mutex
	got []captured
}

func (f *fakeReporter) Capture(_ context.Context, err error, fields map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, captured{err, fields})
}

func (f *fakeReporter) all() []captured {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]captured(nil), f.got...)
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newLog() (*slog.Logger, *syncBuffer) {
	var buf syncBuffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

// runSteps runs the loop until step has been called n times, then cancels it and waits for Run to return.
func runSteps(t *testing.T, l Loop, n int32, step Step) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	var calls atomic.Int32
	done := make(chan struct{})
	go func() {
		l.Run(ctx, func(ctx context.Context) (bool, error) {
			if calls.Add(1) >= n {
				cancel()
			}
			return step(ctx)
		})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("loop did not stop after %d steps (ran %d)", n, calls.Load())
	}
}

func TestALoopSurvivesAPanicAndReportsItWithItsStack(t *testing.T) {
	log, buf := newLog()
	rep := &fakeReporter{}
	var calls atomic.Int32
	runSteps(t, Loop{Name: "sweeper", Interval: time.Millisecond, Log: log, Reporter: rep}, 3, func(context.Context) (bool, error) {
		if calls.Add(1) == 1 {
			var m map[string]int
			//lint:ignore SA5000 deliberate: a nil map write is a real runtime error, which the loop must survive
			m["boom"]++
		}
		return false, nil
	})
	if calls.Load() != 3 {
		t.Fatalf("the loop stopped after the panic: %d steps ran, want 3", calls.Load())
	}
	got := rep.all()
	if len(got) != 1 || got[0].fields["component"] != "sweeper" || got[0].fields["panic"] != "true" {
		t.Fatalf("reported %+v, want one panic report for sweeper", got)
	}
	var re interface{ RuntimeError() }
	if !errors.As(got[0].err, &re) {
		t.Errorf("the reported error %v does not unwrap to the runtime error", got[0].err)
	}
	if out := buf.String(); !strings.Contains(out, "sweeper panicked") || !strings.Contains(out, "jobs_test.go") {
		t.Errorf("the log does not name the loop and show where it panicked:\n%s", out)
	}
}

func TestFailuresAreLoggedAndReported(t *testing.T) {
	log, buf := newLog()
	rep := &fakeReporter{}
	runSteps(t, Loop{Name: "rollups", Interval: time.Millisecond, Log: log, Reporter: rep}, 1, func(context.Context) (bool, error) {
		return true, errors.New("database unavailable")
	})
	// runSteps canceled the context before that step returned: a failure while shutting down is not a failure.
	if len(rep.all()) != 0 {
		t.Fatalf("a failure while shutting down was reported: %+v", rep.all())
	}

	var n atomic.Int32
	runSteps(t, Loop{Name: "rollups", Interval: time.Millisecond, Log: log, Reporter: rep}, 2, func(ctx context.Context) (bool, error) {
		if n.Add(1) == 1 {
			return true, errors.New("database unavailable")
		}
		return false, nil
	})
	got := rep.all()
	if len(got) != 1 || got[0].err.Error() != "database unavailable" || got[0].fields["component"] != "rollups" || got[0].fields["panic"] != "" {
		t.Fatalf("reported %+v, want the one failure", got)
	}
	if !strings.Contains(buf.String(), "level=ERROR msg=\"rollups failed\"") {
		t.Errorf("the failure was not logged as an error:\n%s", buf.String())
	}
}

func TestExpectedFailuresAreWarningsOnlyButPanicsAreStillReported(t *testing.T) {
	log, buf := newLog()
	rep := &fakeReporter{}
	var n atomic.Int32
	runSteps(t, Loop{Name: "statusbeat", Interval: time.Millisecond, Log: log, Reporter: rep, Expected: true}, 3, func(context.Context) (bool, error) {
		switch n.Add(1) {
		case 1:
			return false, errors.New("status page unreachable")
		case 2:
			panic("bad response")
		}
		return false, nil
	})
	got := rep.all()
	if len(got) != 1 || got[0].fields["panic"] != "true" {
		t.Fatalf("reported %+v, want only the panic", got)
	}
	if !strings.Contains(buf.String(), "level=WARN msg=\"statusbeat failed\"") {
		t.Errorf("the expected failure was not logged as a warning:\n%s", buf.String())
	}
}

func TestMoreWorkRunsAfterBusyNotInterval(t *testing.T) {
	start := time.Now()
	var n atomic.Int32
	runSteps(t, Loop{Name: "worker", Interval: time.Hour}, 5, func(context.Context) (bool, error) {
		return n.Add(1) < 5, nil
	})
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("five steps with more work took %s: the loop waited a full interval between them", d)
	}
}

func TestAFailedStepWaitsAFullIntervalEvenIfItSaidMore(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	var n atomic.Int32
	Loop{Name: "worker", Interval: time.Hour, Log: slog.New(slog.DiscardHandler)}.Run(ctx, func(context.Context) (bool, error) {
		n.Add(1)
		return true, errors.New("claim failed")
	})
	if n.Load() != 1 {
		t.Fatalf("a failing step ran %d times in 200 ms with an hour's interval: the loop spun on the error", n.Load())
	}
}

func TestRunReturnsPromptlyWhenCanceledDuringTheWait(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		Loop{Name: "retention", Interval: time.Hour}.Every(ctx, func(context.Context) error { return nil })
		close(done)
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run kept waiting for the interval after its context was canceled")
	}
}

func TestGoRecoversAndReports(t *testing.T) {
	log, _ := newLog()
	rep := &fakeReporter{}
	finished := make(chan struct{})
	Go(t.Context(), "telegram", log, rep, func() {
		defer close(finished)
		panic(errors.New("setup exploded"))
	})
	<-finished
	deadline := time.Now().Add(time.Second)
	for len(rep.all()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	got := rep.all()
	if len(got) != 1 || got[0].fields["component"] != "telegram" || got[0].err.Error() != "panic: setup exploded" {
		t.Fatalf("reported %+v, want the telegram panic", got)
	}
}
