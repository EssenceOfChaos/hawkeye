package checks

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"hawkeye/internal/safehttp"
)

// TCPTarget describes one TCP check: whether Host accepts a connection on Port. Port must be on the TCP list (IsTCPPort).
type TCPTarget struct {
	Host    string
	Port    int
	Timeout time.Duration
	// MaxSharedAge is the oldest shared result this check accepts, when that is less than TCPConfig.ShareWindow; 0 means the window.
	MaxSharedAge time.Duration
}

// TCPConfig turns TCP checks on for a Checker. Only the worker sets it.
type TCPConfig struct {
	// Deny lists HawkEye's own public addresses (production and every regional host), refused like private ones.
	Deny []netip.Prefix
	// ShareWindow is how long a connection result is reused for the same IP:port; 0 means 10 seconds.
	ShareWindow time.Duration
	// AnyPort accepts every port from 1 to 65535 instead of the TCP list. Only a private location's agent sets it: the list keeps HawkEye's
	// own addresses out of abuse reports, and inside the customer's network that risk is theirs (docs/plan-private-locations.md).
	AnyPort bool
}

const (
	defaultTCPShareWindow = 10 * time.Second
	tcpShareMax           = 10000 // shared results kept at most; the oldest go first
)

// tcpSupport holds a Checker's TCP settings and the results it shares. Safe for concurrent use.
type tcpSupport struct {
	deny    []netip.Prefix
	window  time.Duration
	anyPort bool

	mu       sync.Mutex
	entries  map[netip.AddrPort]tcpEntry
	inflight map[netip.AddrPort]chan struct{} // closed when the check dialing that destination finishes
}

type tcpEntry struct {
	res Result
	at  time.Time
}

func newTCPSupport(cfg TCPConfig) *tcpSupport {
	window := cfg.ShareWindow
	if window <= 0 {
		window = defaultTCPShareWindow
	}
	return &tcpSupport{
		deny:     append([]netip.Prefix(nil), cfg.Deny...),
		window:   window,
		anyPort:  cfg.AnyPort,
		entries:  map[netip.AddrPort]tcpEntry{},
		inflight: map[netip.AddrPort]chan struct{}{},
	}
}

// WithTCP turns TCP checks on. Only cmd/worker calls it: the worker is the one process behind the egress firewall, and it keeps the shared
// results. Without it, CheckTCP refuses every target.
func (c *Checker) WithTCP(cfg TCPConfig) *Checker {
	c.tcp = newTCPSupport(cfg)
	return c
}

// TCPEnabled reports whether WithTCP turned TCP checks on.
func (c *Checker) TCPEnabled() bool { return c.tcp != nil }

type freshKey struct{}

// WithFresh returns a context whose TCP checks always open their own connection instead of reusing a shared result, for the re-check that
// confirms a failure or a recovery. The result still replaces the shared one.
func WithFresh(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshKey{}, true)
}

func isFresh(ctx context.Context) bool {
	fresh, _ := ctx.Value(freshKey{}).(bool)
	return fresh
}

// CheckTCP checks that a host accepts a TCP connection on a port, with the same contract as Check: a failed check returns a Result with
// Success=false, and the error is non-nil only when ctx itself was canceled.
//
// The check only connects: it sends nothing, reads nothing and closes the connection at once. The port must be on the TCP list (any port with
// TCPConfig.AnyPort), the host is looked up over IPv4 only, and every answer must be allowed (public by default) and outside TCPConfig.Deny. A
// destination (IP:port) gets at most one connection per share window (or per TCPTarget.MaxSharedAge, for a monitor checked too often to accept an
// older result): checks inside it, from any organization, reuse the last result, with its original time and timings. ResponseTimeMs is DNS plus connect time.
func (c *Checker) CheckTCP(ctx context.Context, t TCPTarget) (Result, error) {
	res := Result{CheckedAt: c.now(), FailedStep: -1}
	fail := func(category, summary string) (Result, error) {
		res.FinishedAt = c.now()
		res.ErrorCategory, res.ErrorSummary = category, summary
		return res, nil
	}
	if c.tcp == nil || !c.tcp.portOK(t.Port) || t.Host == "" {
		return fail(Classify(safehttp.ErrBlocked))
	}

	dialCtx, cancel := context.WithTimeout(ctx, t.Timeout)
	defer cancel()
	allow := c.tcp.allowIP(c.cfg.AllowIP)
	ips, dnsTime, err := c.tcpAddresses(dialCtx, t.Host, func(ip netip.Addr) bool {
		return allow(ip) && (c.cfg.Permit == nil || c.cfg.Permit(t.Host, ip))
	})
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err() // caller shut down; the outcome says nothing about the host
		}
		return fail(classifyTCP(err, t))
	}

	// Share by address, not host name: many names on one Cloudflare or cPanel address are one destination.
	key := netip.AddrPortFrom(ips[0], uint16(t.Port))
	if !isFresh(ctx) {
		for {
			shared, ok, wait := c.tcp.claim(key, c.now(), t.MaxSharedAge)
			if ok {
				return shared, nil
			}
			if wait == nil {
				break // this check dials; the others wait for its result
			}
			select {
			case <-wait:
			case <-dialCtx.Done():
				if ctx.Err() != nil {
					return Result{}, ctx.Err()
				}
				return fail(CatTimeout, timeoutSummary(t))
			}
		}
		defer c.tcp.release(key)
	}

	res.CheckedAt = c.now()
	connectTime, err := c.dialTCP(dialCtx, ips, t, allow)
	res.FinishedAt = c.now()
	if err != nil && ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	res.Timings = timingsFrom(safehttp.PhaseTimes{DNS: dnsTime, Connect: connectTime, Connections: 1})
	if err != nil {
		res.ErrorCategory, res.ErrorSummary = classifyTCP(err, t)
	} else {
		// The sum of the truncated phases, so the response time always equals what the timings show.
		elapsed := min(res.Timings.DNSMs+res.Timings.ConnectMs, 32767)
		res.Success, res.ResponseTimeMs = true, &elapsed
	}
	// The window counts from when the result was produced: a timeout as long as the window must still be shared.
	c.tcp.store(key, res, res.FinishedAt)
	return res.tcpCopy(), nil
}

// tcpAddresses returns the IPv4 addresses to dial for host, every one of them allowed, and how long the lookup took (0 for an address).
func (c *Checker) tcpAddresses(ctx context.Context, host string, allow func(netip.Addr) bool) ([]netip.Addr, time.Duration, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !ip.Is4() || !allow(ip) {
			return nil, 0, safehttp.ErrBlocked // IPv6 is refused when the monitor is saved; this is the second guard
		}
		return []netip.Addr{ip}, 0, nil
	}
	var resolver safehttp.Resolver = net.DefaultResolver
	if c.cfg.Resolver != nil {
		resolver = c.cfg.Resolver
	}
	// The trailing dot makes the name fully qualified, so the resolver's search domains can never turn it into a name on this server's network.
	name := host
	if !strings.HasSuffix(name, ".") {
		name += "."
	}
	start := time.Now()
	answers, err := resolver.LookupNetIP(ctx, "ip4", name)
	elapsed := time.Since(start)
	if err != nil {
		return nil, elapsed, err
	}
	var ips []netip.Addr
	for _, ip := range answers {
		ip = ip.Unmap()
		if !ip.Is4() {
			continue
		}
		// Strict, as for websites: one refused answer refuses the host, so mixed public and private records can't reach an internal address
		// by luck of ordering.
		if !allow(ip) {
			return nil, elapsed, safehttp.ErrBlocked
		}
		ips = append(ips, ip)
	}
	if len(ips) == 0 {
		return nil, elapsed, errNoIPv4
	}
	return ips, elapsed, nil
}

// dialTCP connects to the addresses in order until one accepts, closes that connection unused, and returns the time spent connecting.
// Each address goes through the safe dialer, which checks the address and port again (and, in production, again on the socket itself).
func (c *Checker) dialTCP(ctx context.Context, ips []netip.Addr, t TCPTarget, allow func(netip.Addr) bool) (time.Duration, error) {
	dial := safehttp.NewDialer(safehttp.Config{
		Resolver:    c.cfg.Resolver,
		Dial:        c.cfg.Dial,
		AllowIP:     allow,
		AllowPort:   c.tcp.portOK,
		DialTimeout: t.Timeout,
	})
	phases := &safehttp.Phases{}
	ctx = safehttp.WithPhases(ctx, phases)
	port := strconv.Itoa(t.Port)
	var err error
	for _, ip := range ips {
		var conn net.Conn
		conn, err = dial(ctx, "tcp4", net.JoinHostPort(ip.String(), port))
		if err == nil {
			conn.Close()
			break
		}
		if ctx.Err() != nil || errors.Is(err, safehttp.ErrBlocked) {
			break
		}
	}
	return phases.Snapshot().Connect, err
}

var errNoIPv4 = errors.New("no IPv4 address")

// classifyTCP is Classify, with summaries that name the port. Like Classify's, they never include an address.
func classifyTCP(err error, t TCPTarget) (category, summary string) {
	var (
		dnsErr *net.DNSError
		netErr net.Error
	)
	switch {
	case errors.Is(err, errNoIPv4):
		return CatDNS, truncate(fmt.Sprintf("%s has no IPv4 address", t.Host), maxSummaryLen)
	case errors.Is(err, safehttp.ErrBlocked), errors.As(err, &dnsErr):
		return Classify(err)
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.ECONNRESET):
		return CatConnect, fmt.Sprintf("Connection refused on port %d", t.Port)
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return CatTimeout, timeoutSummary(t)
	}
	return Classify(err)
}

func timeoutSummary(t TCPTarget) string {
	return fmt.Sprintf("No answer on port %d within %d seconds", t.Port, max(1, int(t.Timeout.Round(time.Second)/time.Second)))
}

// portOK reports whether a TCP check may connect to port.
func (s *tcpSupport) portOK(port int) bool {
	if s.anyPort {
		return port >= 1 && port <= 65535
	}
	return IsTCPPort(port)
}

// allowIP is base (the checker's address rule, public addresses by default) with HawkEye's own addresses taken out. Deny applies whatever
// base allows, so a test that lets loopback through still can't reach a denied address.
func (s *tcpSupport) allowIP(base func(netip.Addr) bool) func(netip.Addr) bool {
	if base == nil {
		base = safehttp.IsPublicIP
	}
	return func(a netip.Addr) bool {
		a = a.Unmap()
		for _, p := range s.deny {
			if p.Contains(a) {
				return false
			}
		}
		return base(a)
	}
}

// claim returns the shared result for key when one is inside the window and no older than maxAge (0: any age inside the window). Otherwise,
// when another check is dialing key, it returns a channel that closes when that check finishes; otherwise it records this check as the one
// dialing, and the caller must call release.
func (s *tcpSupport) claim(key netip.AddrPort, now time.Time, maxAge time.Duration) (Result, bool, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	// A result too old for this check stays: a monitor checked less often may still share it.
	tooOld := maxAge > 0 && now.Sub(s.entries[key].at) >= maxAge
	if res, ok := s.lookupLocked(key, now); ok && !tooOld {
		return res, true, nil
	}
	if wait, ok := s.inflight[key]; ok {
		return Result{}, false, wait
	}
	s.inflight[key] = make(chan struct{})
	return Result{}, false, nil
}

func (s *tcpSupport) release(key netip.AddrPort) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if wait, ok := s.inflight[key]; ok {
		close(wait)
		delete(s.inflight, key)
	}
}

func (s *tcpSupport) lookup(key netip.AddrPort, now time.Time) (Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lookupLocked(key, now)
}

func (s *tcpSupport) lookupLocked(key netip.AddrPort, now time.Time) (Result, bool) {
	e, ok := s.entries[key]
	if !ok {
		return Result{}, false
	}
	if now.Sub(e.at) >= s.window {
		delete(s.entries, key)
		return Result{}, false
	}
	return e.res.tcpCopy(), true
}

// store keeps res as key's shared result. Past tcpShareMax entries, expired ones are dropped first and then the oldest.
func (s *tcpSupport) store(key netip.AddrPort, res Result, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[key]; !ok && len(s.entries) >= tcpShareMax {
		for k, e := range s.entries {
			if at.Sub(e.at) >= s.window {
				delete(s.entries, k)
			}
		}
		for len(s.entries) >= tcpShareMax {
			var oldest netip.AddrPort
			var oldestAt time.Time
			for k, e := range s.entries {
				if !oldest.IsValid() || e.at.Before(oldestAt) {
					oldest, oldestAt = k, e.at
				}
			}
			delete(s.entries, oldest)
		}
	}
	s.entries[key] = tcpEntry{res: res.tcpCopy(), at: at}
}

func (s *tcpSupport) size() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

// tcpCopy is r with its own copies of the fields a TCP check sets through pointers, so a shared result can't be changed through a copy.
func (r Result) tcpCopy() Result {
	if r.ResponseTimeMs != nil {
		v := *r.ResponseTimeMs
		r.ResponseTimeMs = &v
	}
	if r.Timings != nil {
		v := *r.Timings
		r.Timings = &v
	}
	return r
}
