package checks

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hawkeye/internal/safehttp"
)

// resolverFunc answers lookups from a function, recording nothing on its own.
type resolverFunc func(network, host string) ([]netip.Addr, error)

func (f resolverFunc) LookupNetIP(_ context.Context, network, host string) ([]netip.Addr, error) {
	return f(network, host)
}

func answers(ips ...string) resolverFunc {
	return func(string, string) ([]netip.Addr, error) {
		out := make([]netip.Addr, len(ips))
		for i, s := range ips {
			out[i] = netip.MustParseAddr(s)
		}
		return out, nil
	}
}

// fakeDial stands in for the network: it records every call and connects to `to` whatever address was asked for, so a target can name a port
// on the TCP list while the test listens on a random one. The checker's own port and address rules still run before it.
type fakeDial struct {
	to    string
	calls atomic.Int32
	mu    sync.Mutex
	addrs []string
	nets  []string
	delay time.Duration
}

func (d *fakeDial) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	d.calls.Add(1)
	d.mu.Lock()
	d.addrs, d.nets = append(d.addrs, addr), append(d.nets, network)
	d.mu.Unlock()
	if d.delay > 0 {
		time.Sleep(d.delay)
	}
	var nd net.Dialer
	return nd.DialContext(ctx, "tcp4", d.to)
}

// tcpListener accepts connections and reports how many bytes each one sent before it closed.
func tcpListener(t *testing.T) (addr string, sent <-chan int) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	ch := make(chan int, 16)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				conn.SetReadDeadline(time.Now().Add(5 * time.Second))
				n, _ := io.Copy(io.Discard, conn)
				ch <- int(n)
			}()
		}
	}()
	return ln.Addr().String(), ch
}

// closedPort is a loopback address nothing listens on.
func closedPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

// tcpChecker is a Checker with TCP checks on, loopback allowed (every other address rule still applies), a fixed clock and the given fakes.
func tcpChecker(r safehttp.Resolver, d *fakeDial, cfg TCPConfig) (*Checker, *atomic.Int64) {
	c := NewChecker(safehttp.Config{
		Resolver: r,
		Dial:     d.dial,
		AllowIP:  func(a netip.Addr) bool { return a == netip.MustParseAddr("127.0.0.1") || safehttp.IsPublicIP(a) },
		// A permissive port rule here must not widen the TCP list: CheckTCP applies IsTCPPort itself.
		AllowPort: func(int) bool { return true },
	}).WithTCP(cfg)
	var clock atomic.Int64
	base := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return base.Add(time.Duration(clock.Load())) }
	return c, &clock
}

func checkTCP(t *testing.T, c *Checker, ctx context.Context, tg TCPTarget) Result {
	t.Helper()
	if tg.Timeout == 0 {
		tg.Timeout = 2 * time.Second
	}
	res, err := c.CheckTCP(ctx, tg)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestTCPConnects(t *testing.T) {
	addr, sent := tcpListener(t)
	d := &fakeDial{to: addr}
	var lookups []string
	r := resolverFunc(func(network, host string) ([]netip.Addr, error) {
		lookups = append(lookups, network+" "+host)
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	})
	c, _ := tcpChecker(r, d, TCPConfig{})
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	if !res.Success || res.ErrorCategory != "" || res.ErrorSummary != "" || res.ResponseTimeMs == nil || *res.ResponseTimeMs < 0 {
		t.Fatalf("%+v", res)
	}
	if res.Timings == nil || res.Timings.ConnectMs < 0 || res.Timings.TLSMs != 0 || res.Timings.WaitMs != 0 || res.Timings.Redirects != 0 {
		t.Fatalf("timings %+v", res.Timings)
	}
	if *res.ResponseTimeMs != res.Timings.DNSMs+res.Timings.ConnectMs {
		t.Fatalf("response time %d, timings %+v", *res.ResponseTimeMs, res.Timings)
	}
	// Looked up over IPv4 only, fully qualified, and the validated literal was dialed over tcp4.
	if !reflect.DeepEqual(lookups, []string{"ip4 db.example.com."}) {
		t.Fatalf("lookups %v", lookups)
	}
	if !reflect.DeepEqual(d.addrs, []string{"127.0.0.1:5432"}) || !reflect.DeepEqual(d.nets, []string{"tcp4"}) {
		t.Fatalf("dialed %v over %v", d.addrs, d.nets)
	}
	select {
	case n := <-sent:
		if n != 0 {
			t.Fatalf("the check sent %d bytes", n)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("connection was not closed")
	}
}

func TestTCPAddressLiteralSkipsLookup(t *testing.T) {
	addr, _ := tcpListener(t)
	d := &fakeDial{to: addr}
	r := resolverFunc(func(string, string) ([]netip.Addr, error) {
		t.Error("an address was looked up")
		return nil, errors.New("unexpected")
	})
	c, _ := tcpChecker(r, d, TCPConfig{})
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "127.0.0.1", Port: 22})
	if !res.Success || res.Timings == nil || res.Timings.DNSMs != 0 {
		t.Fatalf("%+v %+v", res, res.Timings)
	}
}

func TestTCPRefused(t *testing.T) {
	d := &fakeDial{to: closedPort(t)}
	c, _ := tcpChecker(answers("127.0.0.1"), d, TCPConfig{})
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	if res.Success || res.ErrorCategory != CatConnect || res.ErrorSummary != "Connection refused on port 5432" {
		t.Fatalf("%+v", res)
	}
	if res.ResponseTimeMs != nil || res.Timings == nil {
		t.Fatalf("%+v", res)
	}
}

func TestTCPTimeout(t *testing.T) {
	var calls atomic.Int32
	c, _ := tcpChecker(answers("127.0.0.1"), &fakeDial{}, TCPConfig{})
	c.cfg.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		calls.Add(1)
		<-ctx.Done()
		return nil, &net.OpError{Op: "dial", Net: "tcp4", Err: ctx.Err()}
	}
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 6379, Timeout: time.Second})
	if res.Success || res.ErrorCategory != CatTimeout || res.ErrorSummary != "No answer on port 6379 within 1 seconds" || calls.Load() != 1 {
		t.Fatalf("%+v (dials %d)", res, calls.Load())
	}
}

func TestTCPCallerCanceled(t *testing.T) {
	c, _ := tcpChecker(answers("127.0.0.1"), &fakeDial{}, TCPConfig{})
	ctx, cancel := context.WithCancel(t.Context())
	c.cfg.Dial = func(context.Context, string, string) (net.Conn, error) {
		cancel()
		return nil, context.Canceled
	}
	if _, err := c.CheckTCP(ctx, TCPTarget{Host: "db.example.com", Port: 6379, Timeout: time.Second}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func TestTCPPortOffListBlocked(t *testing.T) {
	for _, port := range []int{25, 23, 80, 443, 2375, 11211, 0, 70000} {
		d := &fakeDial{to: closedPort(t)}
		var lookups atomic.Int32
		r := resolverFunc(func(string, string) ([]netip.Addr, error) {
			lookups.Add(1)
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		})
		c, _ := tcpChecker(r, d, TCPConfig{})
		res := checkTCP(t, c, t.Context(), TCPTarget{Host: "mail.example.com", Port: port})
		if res.Success || res.ErrorCategory != CatBlocked || d.calls.Load() != 0 || lookups.Load() != 0 {
			t.Fatalf("port %d: %+v (dials %d, lookups %d)", port, res, d.calls.Load(), lookups.Load())
		}
	}
}

func TestTCPPrivateAddressBlocked(t *testing.T) {
	for _, ip := range []string{"10.0.0.5", "192.168.1.1", "169.254.169.254", "127.0.0.2", "0.0.0.0", "100.64.0.1"} {
		d := &fakeDial{to: closedPort(t)}
		c, _ := tcpChecker(answers(ip), d, TCPConfig{})
		res := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
		if res.ErrorCategory != CatBlocked || d.calls.Load() != 0 || res.Timings != nil {
			t.Fatalf("%s: %+v (dials %d)", ip, res, d.calls.Load())
		}
		// The same address typed in directly.
		res = checkTCP(t, c, t.Context(), TCPTarget{Host: ip, Port: 5432})
		if res.ErrorCategory != CatBlocked || d.calls.Load() != 0 {
			t.Fatalf("literal %s: %+v (dials %d)", ip, res, d.calls.Load())
		}
	}
}

func TestTCPMixedPublicPrivateAnswersBlocked(t *testing.T) {
	for _, order := range [][]string{{"1.1.1.1", "10.0.0.5"}, {"10.0.0.5", "1.1.1.1"}} {
		d := &fakeDial{to: closedPort(t)}
		c, _ := tcpChecker(answers(order...), d, TCPConfig{})
		res := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
		if res.ErrorCategory != CatBlocked || d.calls.Load() != 0 {
			t.Fatalf("%v: %+v (dials %d)", order, res, d.calls.Load())
		}
	}
}

func TestTCPDeniedOwnAddressBlocked(t *testing.T) {
	deny := []netip.Prefix{netip.MustParsePrefix("1.1.1.0/24"), netip.MustParsePrefix("127.0.0.1/32")}
	for _, host := range []string{"own.example.com", "1.1.1.7", "127.0.0.1"} {
		addr, _ := tcpListener(t)
		d := &fakeDial{to: addr}
		r := answers("1.1.1.7")
		// Deny still applies although the test's AllowIP lets loopback through.
		c, _ := tcpChecker(r, d, TCPConfig{Deny: deny})
		res := checkTCP(t, c, t.Context(), TCPTarget{Host: host, Port: 22})
		if res.ErrorCategory != CatBlocked || d.calls.Load() != 0 {
			t.Fatalf("%s: %+v (dials %d)", host, res, d.calls.Load())
		}
	}
}

func TestTCPIPv6LiteralBlocked(t *testing.T) {
	d := &fakeDial{to: closedPort(t)}
	c, _ := tcpChecker(answers("1.1.1.1"), d, TCPConfig{})
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "2606:4700::1111", Port: 22})
	if res.ErrorCategory != CatBlocked || d.calls.Load() != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestTCPNoIPv4Address(t *testing.T) {
	d := &fakeDial{to: closedPort(t)}
	c, _ := tcpChecker(answers("2606:4700::1111"), d, TCPConfig{})
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	if res.ErrorCategory != CatDNS || res.ErrorSummary != "db.example.com has no IPv4 address" || d.calls.Load() != 0 {
		t.Fatalf("%+v", res)
	}
}

func TestTCPUnresolvable(t *testing.T) {
	d := &fakeDial{to: closedPort(t)}
	c, _ := tcpChecker(nxResolver{}, d, TCPConfig{})
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "nope.example.com", Port: 5432})
	if res.ErrorCategory != CatDNS || d.calls.Load() != 0 || res.Timings != nil {
		t.Fatalf("%+v", res)
	}
}

func TestTCPSharesResultWithinWindow(t *testing.T) {
	addr, _ := tcpListener(t)
	d := &fakeDial{to: addr}
	c, clock := tcpChecker(answers("127.0.0.1"), d, TCPConfig{})
	first := checkTCP(t, c, t.Context(), TCPTarget{Host: "a.example.com", Port: 8443})
	clock.Add(int64(time.Second))
	// Another host name on the same address shares the result too.
	second := checkTCP(t, c, t.Context(), TCPTarget{Host: "b.example.com", Port: 8443})
	if d.calls.Load() != 1 {
		t.Fatalf("dials %d", d.calls.Load())
	}
	if !reflect.DeepEqual(first, second) || !first.Success {
		t.Fatalf("first %+v, second %+v", first, second)
	}
	// The copy is the caller's own: changing it leaves the shared result alone.
	*second.ResponseTimeMs, second.Timings.ConnectMs, second.Region = 99999, 99999, "eu"
	third := checkTCP(t, c, t.Context(), TCPTarget{Host: "a.example.com", Port: 8443})
	if !reflect.DeepEqual(first, third) {
		t.Fatalf("first %+v, third %+v", first, third)
	}
	// A different port on the same address is a different destination.
	checkTCP(t, c, t.Context(), TCPTarget{Host: "a.example.com", Port: 2083})
	if d.calls.Load() != 2 {
		t.Fatalf("dials %d", d.calls.Load())
	}
}

func TestTCPSharesFailures(t *testing.T) {
	d := &fakeDial{to: closedPort(t)}
	c, _ := tcpChecker(answers("127.0.0.1"), d, TCPConfig{})
	first := checkTCP(t, c, t.Context(), TCPTarget{Host: "a.example.com", Port: 5432})
	second := checkTCP(t, c, t.Context(), TCPTarget{Host: "a.example.com", Port: 5432})
	if d.calls.Load() != 1 || !reflect.DeepEqual(first, second) || first.ErrorCategory != CatConnect {
		t.Fatalf("dials %d, %+v %+v", d.calls.Load(), first, second)
	}
}

func TestTCPConcurrentChecksDialOnce(t *testing.T) {
	addr, _ := tcpListener(t)
	d := &fakeDial{to: addr, delay: 50 * time.Millisecond}
	c, _ := tcpChecker(answers("127.0.0.1"), d, TCPConfig{})
	var wg sync.WaitGroup
	results := make([]Result, 8)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := c.CheckTCP(t.Context(), TCPTarget{Host: "db.example.com", Port: 5432, Timeout: 2 * time.Second})
			if err != nil {
				t.Error(err)
			}
			results[i] = res
		}()
	}
	wg.Wait()
	if d.calls.Load() != 1 {
		t.Fatalf("dials %d", d.calls.Load())
	}
	for _, r := range results {
		if !reflect.DeepEqual(r, results[0]) || !r.Success {
			t.Fatalf("%+v vs %+v", r, results[0])
		}
	}
}

func TestTCPWaitingCheckKeepsItsOwnTimeout(t *testing.T) {
	c, _ := tcpChecker(answers("127.0.0.1"), &fakeDial{}, TCPConfig{})
	dialing := make(chan struct{})
	var calls atomic.Int32
	c.cfg.Dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		calls.Add(1)
		close(dialing)
		<-ctx.Done()
		return nil, &net.OpError{Op: "dial", Net: "tcp4", Err: ctx.Err()}
	}
	done := make(chan Result)
	go func() {
		res, _ := c.CheckTCP(t.Context(), TCPTarget{Host: "db.example.com", Port: 5432, Timeout: 2 * time.Second})
		done <- res
	}()
	<-dialing
	start := time.Now()
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432, Timeout: time.Second})
	if res.ErrorCategory != CatTimeout || res.ErrorSummary != "No answer on port 5432 within 1 seconds" || time.Since(start) > 2*time.Second {
		t.Fatalf("%+v after %v", res, time.Since(start))
	}
	if first := <-done; first.ErrorCategory != CatTimeout || calls.Load() != 1 {
		t.Fatalf("%+v (dials %d)", first, calls.Load())
	}
}

func TestTCPFreshContextBypassesCache(t *testing.T) {
	addr, _ := tcpListener(t)
	d := &fakeDial{to: addr}
	c, clock := tcpChecker(answers("127.0.0.1"), d, TCPConfig{})
	checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	clock.Add(int64(time.Second))
	fresh := checkTCP(t, c, WithFresh(t.Context()), TCPTarget{Host: "db.example.com", Port: 5432})
	if d.calls.Load() != 2 {
		t.Fatalf("dials %d", d.calls.Load())
	}
	// The fresh result replaces the shared one.
	clock.Add(int64(time.Second))
	again := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	if d.calls.Load() != 2 || !reflect.DeepEqual(fresh, again) {
		t.Fatalf("dials %d, %+v %+v", d.calls.Load(), fresh, again)
	}
}

func TestTCPSharesTimeoutAsLongAsWindow(t *testing.T) {
	c, clock := tcpChecker(answers("127.0.0.1"), &fakeDial{}, TCPConfig{})
	var calls atomic.Int32
	c.cfg.Dial = func(context.Context, string, string) (net.Conn, error) {
		calls.Add(1)
		clock.Add(int64(10 * time.Second)) // a silently filtered port: the whole 10 s timeout passes during the dial
		return nil, &net.OpError{Op: "dial", Net: "tcp4", Err: context.DeadlineExceeded}
	}
	first := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432, Timeout: 10 * time.Second})
	if first.ErrorCategory != CatTimeout {
		t.Fatalf("%+v", first)
	}
	clock.Add(int64(time.Second))
	second := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432, Timeout: 10 * time.Second})
	if calls.Load() != 1 || !reflect.DeepEqual(first, second) {
		t.Fatalf("dials %d, %+v %+v", calls.Load(), first, second)
	}
	// The shared copy keeps its original start time.
	if second.FinishedAt.Sub(second.CheckedAt) != 10*time.Second {
		t.Fatalf("%v %v", second.CheckedAt, second.FinishedAt)
	}
}

func TestTCPCacheExpires(t *testing.T) {
	addr, _ := tcpListener(t)
	d := &fakeDial{to: addr}
	c, clock := tcpChecker(answers("127.0.0.1"), d, TCPConfig{})
	first := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	clock.Add(int64(11 * time.Second))
	second := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	if d.calls.Load() != 2 || !second.CheckedAt.After(first.CheckedAt) {
		t.Fatalf("dials %d, %v %v", d.calls.Load(), first.CheckedAt, second.CheckedAt)
	}
	// A custom window.
	c2, clock2 := tcpChecker(answers("127.0.0.1"), d, TCPConfig{ShareWindow: 30 * time.Second})
	checkTCP(t, c2, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	clock2.Add(int64(20 * time.Second))
	checkTCP(t, c2, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432})
	if d.calls.Load() != 3 {
		t.Fatalf("dials %d", d.calls.Load())
	}
}

// A check that runs often asks for a younger result than the window allows: a 15-second monitor shown a 10-second-old answer would lose most
// of the speed it was set up for. Slower checks still share the older result, and the window stays the upper limit.
func TestTCPSharedResultIsNoOlderThanTheCheckAccepts(t *testing.T) {
	addr, _ := tcpListener(t)
	d := &fakeDial{to: addr}
	c, clock := tcpChecker(answers("127.0.0.1"), d, TCPConfig{})
	check := func(maxAge time.Duration) Result {
		return checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 5432, MaxSharedAge: maxAge})
	}
	for _, step := range []struct {
		name   string
		after  time.Duration
		maxAge time.Duration
		dials  int32
	}{
		{"the first check dials", 0, 5 * time.Second, 1},
		{"4 seconds old is young enough", 4 * time.Second, 5 * time.Second, 1},
		{"6 seconds old is still shared with a slower check", 2 * time.Second, 20 * time.Second, 1},
		{"and with one that sets no age", 0, 0, 1},
		{"but is too old for a 15-second monitor", 0, 5 * time.Second, 2},
		{"whose result the others then share", 9 * time.Second, 20 * time.Second, 2},
		{"until the window ends, whatever age a check accepts", 2 * time.Second, 20 * time.Second, 3},
	} {
		clock.Add(int64(step.after))
		check(step.maxAge)
		if got := d.calls.Load(); got != step.dials {
			t.Fatalf("%s: %d connections, want %d", step.name, got, step.dials)
		}
	}
}

func TestTCPCacheBounded(t *testing.T) {
	s := newTCPSupport(TCPConfig{})
	base := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	for i := range tcpShareMax + 5 {
		key := netip.AddrPortFrom(netip.AddrFrom4([4]byte{1, byte(i >> 16), byte(i >> 8), byte(i)}), 22)
		s.store(key, Result{CheckedAt: base}, base.Add(time.Duration(i)*time.Microsecond))
	}
	if n := s.size(); n > tcpShareMax {
		t.Fatalf("%d entries", n)
	}
	// The oldest went first.
	if _, ok := s.lookup(netip.AddrPortFrom(netip.AddrFrom4([4]byte{1, 0, 0, 0}), 22), base.Add(time.Second)); ok {
		t.Fatal("oldest entry kept")
	}
	if _, ok := s.lookup(netip.AddrPortFrom(netip.AddrFrom4([4]byte{1, 0, 0x27, 0x14}), 22), base.Add(time.Second)); !ok {
		t.Fatal("newest entry dropped")
	}
}

func TestTCPWithoutWithTCPNeverDials(t *testing.T) {
	d := &fakeDial{to: closedPort(t)}
	c := NewChecker(safehttp.Config{Resolver: answers("1.1.1.1"), Dial: d.dial})
	if c.TCPEnabled() {
		t.Fatal("enabled without WithTCP")
	}
	res := checkTCP(t, c, t.Context(), TCPTarget{Host: "db.example.com", Port: 22})
	if res.ErrorCategory != CatBlocked || d.calls.Load() != 0 {
		t.Fatalf("%+v", res)
	}
	if !c.WithTCP(TCPConfig{}).TCPEnabled() {
		t.Fatal("not enabled after WithTCP")
	}
}
