package agent

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/checks"
)

func checker(t *testing.T, allow, deny string) *checks.Checker {
	t.Helper()
	return checks.NewChecker(mustRules(t, allow, deny).SafeHTTP()).WithTCP(checks.TCPConfig{AnyPort: true})
}

func check(t *testing.T, c *checks.Checker, url string) checks.Result {
	t.Helper()
	res, err := c.Check(t.Context(), checks.Target{URL: url, Method: http.MethodGet, Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// A service on the agent's own host, on an ordinary high port: reachable only once loopback is allowed.
func TestChecksFollowTheRules(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer site.Close()

	if res := check(t, checker(t, "", ""), site.URL); res.Success || res.ErrorCategory != checks.CatBlocked {
		t.Fatalf("loopback by default: %+v", res)
	}
	if res := check(t, checker(t, "127.0.0.1", ""), site.URL); !res.Success {
		t.Fatalf("loopback allowed: %+v", res)
	}
	if res := check(t, checker(t, "127.0.0.0/8", "127.0.0.1"), site.URL); res.Success || res.ErrorCategory != checks.CatBlocked {
		t.Fatalf("denied: %+v", res)
	}
	for _, meta := range []string{"http://169.254.169.254/latest/meta-data/", "http://[fd00:ec2::254]/", "http://100.100.100.200/"} {
		if res := check(t, checker(t, "0.0.0.0/0, ::/0", ""), meta); res.Success || res.ErrorCategory != checks.CatBlocked {
			t.Errorf("%s: %+v", meta, res)
		}
	}
}

// Every redirect is judged by the rules again, by its own host name.
func TestARedirectOffTheAllowListIsRefused(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound) // http://127.0.0.1:port: an address the list doesn't name
	}))
	defer redirect.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(redirect.URL, "http://"))
	res := check(t, checker(t, "localhost", ""), "http://localhost:"+port+"/")
	if res.Success || res.ErrorCategory != checks.CatBlocked {
		t.Fatalf("redirect off the list: %+v", res)
	}
	if res := check(t, checker(t, "localhost, 127.0.0.1", ""), "http://localhost:"+port+"/"); !res.Success {
		t.Fatalf("redirect within the list: %+v", res)
	}
}

// TCP checks from an agent take any port, under the same rules.
func TestTCPChecksTakeAnyPort(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	target := checks.TCPTarget{Host: "127.0.0.1", Port: port, Timeout: 2 * time.Second}
	if checks.IsTCPPort(port) {
		t.Skipf("port %d happens to be on the TCP list", port)
	}
	res, err := checker(t, "127.0.0.1", "").CheckTCP(t.Context(), target)
	if err != nil || !res.Success {
		t.Fatalf("allowed: %+v, %v", res, err)
	}
	res, err = checker(t, "", "").CheckTCP(t.Context(), target)
	if err != nil || res.Success || res.ErrorCategory != checks.CatBlocked {
		t.Fatalf("loopback by default: %+v, %v", res, err)
	}
	// HawkEye's own workers still keep to the list.
	res, _ = checks.NewChecker(mustRules(t, "127.0.0.1", "").SafeHTTP()).WithTCP(checks.TCPConfig{}).CheckTCP(t.Context(), target)
	if res.Success || res.ErrorCategory != checks.CatBlocked {
		t.Fatalf("port %s off the list without AnyPort: %+v", strconv.Itoa(port), res)
	}
}
