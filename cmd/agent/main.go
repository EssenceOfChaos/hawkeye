// Command agent is HawkEye's private location agent: run it inside your network, and it checks the monitors you assign to its location
// (docs/plan-private-locations.md). It only makes outbound HTTPS requests to HawkEye; nothing needs to reach it from outside.
//
// Settings are environment variables:
//
//	HAWKEYE_AGENT_KEY          the location's agent key (hka_…), required
//	HAWKEYE_URL                HawkEye's address; default https://hawkeye.observer
//	HAWKEYE_AGENT_CONCURRENCY  checks run at once; default 10
//	HAWKEYE_AGENT_ALLOW        what checks may reach: addresses, networks, host names or *.domain (recommended)
//	HAWKEYE_AGENT_DENY         what checks may never reach, in the same form
//	HAWKEYE_AGENT_HEALTH_ADDR  where to serve GET /health for your own orchestrator, such as 127.0.0.1:9300; off when empty
//
// `agent version` prints the version, `agent licenses` its license and the third-party notices, and `agent healthcheck` checks a running
// agent's health endpoint (for container health checks).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"hawkeye/internal/agent"
	"hawkeye/internal/healthcheck"
)

const defaultURL = "https://hawkeye.observer"

func main() {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Println(agent.Version)
			return
		case "licenses", "--licenses":
			fmt.Println(licenseLine)
			fmt.Println()
			fmt.Print(notices)
			return
		case "healthcheck":
			addr := os.Getenv("HAWKEYE_AGENT_HEALTH_ADDR")
			if addr == "" {
				fmt.Fprintln(os.Stderr, "HAWKEYE_AGENT_HEALTH_ADDR is not set, so there is no health endpoint to check")
				os.Exit(1)
			}
			if err := healthcheck.Check(context.Background(), "http://"+localAddr(addr)+"/health"); err != nil {
				fmt.Fprintln(os.Stderr, "unhealthy:", err)
				os.Exit(1)
			}
			return
		}
	}

	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	opts, healthAddr, err := settings(os.Getenv)
	if err != nil {
		log.Error("cannot start", "error", err)
		os.Exit(2)
	}
	opts.Log = log
	log.Info(licenseLine, "notices", "hawkeye-agent licenses")
	a, err := agent.New(opts)
	if err != nil {
		log.Error("cannot start", "error", err)
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if healthAddr != "" {
		srv := &http.Server{Addr: healthAddr, Handler: a.HealthHandler(), ReadHeaderTimeout: 5 * time.Second}
		go func() {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("health endpoint stopped", "addr", healthAddr, "error", err)
			}
		}()
		defer srv.Close()
	}
	if err := a.Run(ctx); err != nil {
		log.Error("agent stopped", "error", err)
		os.Exit(1)
	}
}

// settings reads the environment. It refuses an http:// HawkEye URL (the key and check credentials would travel in the clear) unless
// HAWKEYE_AGENT_ALLOW_HTTP=1, which is for development against a local HawkEye only.
func settings(env func(string) string) (agent.Options, string, error) {
	var o agent.Options
	o.Key = strings.TrimSpace(env("HAWKEYE_AGENT_KEY"))
	if !strings.HasPrefix(o.Key, "hka_") {
		return o, "", errors.New("HAWKEYE_AGENT_KEY must be set to the location's agent key (it starts with hka_); create one on the Private locations page")
	}
	o.URL = strings.TrimSpace(env("HAWKEYE_URL"))
	if o.URL == "" {
		o.URL = defaultURL
	}
	u, err := url.Parse(o.URL)
	switch {
	case err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || (u.Scheme != "https" && u.Scheme != "http"):
		return o, "", fmt.Errorf("HAWKEYE_URL %q is not an address such as %s", o.URL, defaultURL)
	case u.Scheme == "http" && env("HAWKEYE_AGENT_ALLOW_HTTP") != "1":
		return o, "", errors.New("HAWKEYE_URL must start with https://")
	}
	if c := env("HAWKEYE_AGENT_CONCURRENCY"); c != "" {
		n, err := strconv.Atoi(c)
		if err != nil || n < 1 || n > 100 {
			return o, "", errors.New("HAWKEYE_AGENT_CONCURRENCY must be a number from 1 to 100")
		}
		o.Concurrency = n
	}
	if o.Rules, err = agent.ParseRules(env("HAWKEYE_AGENT_ALLOW"), env("HAWKEYE_AGENT_DENY")); err != nil {
		return o, "", err
	}
	o.Hostname, _ = os.Hostname()
	health := strings.TrimSpace(env("HAWKEYE_AGENT_HEALTH_ADDR"))
	if health != "" {
		if _, _, err := net.SplitHostPort(health); err != nil {
			return o, "", fmt.Errorf("HAWKEYE_AGENT_HEALTH_ADDR %q must be host:port, such as 127.0.0.1:9300", health)
		}
	}
	return o, health, nil
}

// localAddr turns a listen address into one to connect to: ":9300" and "0.0.0.0:9300" are reached on 127.0.0.1.
func localAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
