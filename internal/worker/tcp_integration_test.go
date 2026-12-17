package worker_test

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/checks"
	"hawkeye/internal/incidents"
	"hawkeye/internal/regions"
	"hawkeye/internal/reports"
	"hawkeye/internal/results"
	"hawkeye/internal/safehttp"
	"hawkeye/internal/worker"
)

// tcpDial stands in for the network: every connection goes to a local listener whatever port the monitor names, except that the first
// `refuse` connections are refused. It counts the connections attempted.
type tcpDial struct {
	to     string
	refuse int32
	calls  atomic.Int32
}

func newTCPDial(t *testing.T, refuse int32) *tcpDial {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	return &tcpDial{to: ln.Addr().String(), refuse: refuse}
}

func (d *tcpDial) dial(ctx context.Context, _, addr string) (net.Conn, error) {
	if d.calls.Add(1) <= d.refuse {
		return nil, &net.OpError{Op: "dial", Net: "tcp4", Err: syscall.ECONNREFUSED}
	}
	var nd net.Dialer
	return nd.DialContext(ctx, "tcp4", d.to)
}

// tcpWorker is the worker as cmd/worker builds it (TCP checks on), with immediate re-checks and its connections going to d.
func (e *env) tcpWorker(d *tcpDial) *worker.Worker {
	checker := checks.NewChecker(safehttp.Config{
		Dial:      d.dial,
		AllowIP:   func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") },
		AllowPort: func(int) bool { return true },
	}).WithTCP(checks.TCPConfig{})
	store := results.NewStore(e.pool, checks.Thresholds{Failure: 2, Recovery: 2}, incidents.Engine{}).WithRecheck(recheckDelay).WithRegions(regions.Default())
	return worker.New(e.pool, checker, store, worker.Config{Concurrency: 1, PollInterval: 10 * time.Millisecond}, e.m, quiet)
}

func (e *env) tcpMonitor(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, kind, tcp_port, check_interval_seconds, timeout_seconds)
		VALUES ($1, 'db', '127.0.0.1', 'tcp', 5432, 60, 2) RETURNING id`, e.org).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestWorkerRecordsTCPCheck(t *testing.T) {
	e := newEnv(t)
	d := newTCPDial(t, 0)
	id := e.tcpMonitor(t)
	e.round(t, e.tcpWorker(d))

	if s := e.state(t, id); s.Status != checks.StatusUp || s.Successes != 1 {
		t.Fatalf("state %+v", s)
	}
	r := reports.Range{From: time.Now().Add(-time.Hour), To: time.Now().Add(time.Minute), RetentionDays: 90}
	list, _, err := reports.Results(t.Context(), e.pool, e.org, id, r, 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %d", err, len(list))
	}
	if res := list[0]; !res.Success || res.ResponseTimeMs == nil || res.Timings == nil || res.Timings.TLSMs != 0 || res.Timings.WaitMs != 0 {
		t.Fatalf("result %+v timings %+v", res, res.Timings)
	}
	if d.calls.Load() != 1 {
		t.Fatalf("%d connections", d.calls.Load())
	}
}

// The re-check that confirms a first failure opens its own connection, though the failure it confirms is still being shared.
func TestWorkerRecheckDialsFresh(t *testing.T) {
	e := newEnv(t)
	d := newTCPDial(t, 1)
	id := e.tcpMonitor(t)
	w := e.tcpWorker(d)

	e.tick(t, e.sched, id)
	e.drain(t, id, w)
	if got := e.resultFlags(t, id); got != "fail,ok+re" || d.calls.Load() != 2 {
		t.Fatalf("results %s, %d connections", got, d.calls.Load())
	}
	if s := e.state(t, id); s.Status != checks.StatusUp || s.Failures != 0 {
		t.Fatalf("state %+v", s)
	}
}

// A worker built without TCP support (a misconfiguration) never records a failure for a TCP monitor: the job goes back to the queue.
func TestWorkerWithoutTCPSupportRecordsNothing(t *testing.T) {
	e := newEnv(t)
	id := e.tcpMonitor(t)
	e.pool.Exec(t.Context(), `UPDATE monitors SET next_check_at = now() WHERE id = $1`, id)
	if _, err := e.sched.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
	if worked, err := e.worker(loopbackCfg()).ProcessOne(t.Context()); !worked || err != nil {
		t.Fatalf("worked=%v err=%v", worked, err)
	}
	if n := e.results(t, id); n != 0 {
		t.Fatalf("%d results recorded", n)
	}
	var jobs int
	e.pool.QueryRow(t.Context(), `SELECT count(*) FROM check_jobs WHERE monitor_id = $1`, id).Scan(&jobs)
	if jobs != 1 {
		t.Fatalf("%d jobs: the job must stay queued", jobs)
	}
}
