package main

import (
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestSettings(t *testing.T) {
	key := "hka_" + strings.Repeat("a", 43)
	o, health, err := settings(envOf(map[string]string{"HAWKEYE_AGENT_KEY": key}))
	if err != nil || o.URL != defaultURL || o.Key != key || o.Concurrency != 0 || health != "" || o.Rules.Restricted() {
		t.Fatalf("defaults: %+v %q %v", o, health, err)
	}
	o, health, err = settings(envOf(map[string]string{"HAWKEYE_AGENT_KEY": key, "HAWKEYE_URL": "https://hawkeye.example/", "HAWKEYE_AGENT_CONCURRENCY": "25",
		"HAWKEYE_AGENT_ALLOW": "10.0.0.0/8", "HAWKEYE_AGENT_HEALTH_ADDR": "127.0.0.1:9300"}))
	if err != nil || o.URL != "https://hawkeye.example/" || o.Concurrency != 25 || health != "127.0.0.1:9300" || !o.Rules.Restricted() {
		t.Fatalf("set: %+v %q %v", o, health, err)
	}

	for name, env := range map[string]map[string]string{
		"no key":          {},
		"an API key":      {"HAWKEYE_AGENT_KEY": "hk_" + strings.Repeat("a", 43)},
		"plain http":      {"HAWKEYE_AGENT_KEY": key, "HAWKEYE_URL": "http://hawkeye.example"},
		"not a URL":       {"HAWKEYE_AGENT_KEY": key, "HAWKEYE_URL": "hawkeye.example"},
		"credentials":     {"HAWKEYE_AGENT_KEY": key, "HAWKEYE_URL": "https://user:pw@hawkeye.example"},
		"concurrency 0":   {"HAWKEYE_AGENT_KEY": key, "HAWKEYE_AGENT_CONCURRENCY": "0"},
		"concurrency 500": {"HAWKEYE_AGENT_KEY": key, "HAWKEYE_AGENT_CONCURRENCY": "500"},
		"bad allow list":  {"HAWKEYE_AGENT_KEY": key, "HAWKEYE_AGENT_ALLOW": "10.0.0.0/40"},
		"bad health addr": {"HAWKEYE_AGENT_KEY": key, "HAWKEYE_AGENT_HEALTH_ADDR": "9300"},
	} {
		if _, _, err := settings(envOf(env)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Plain http only for development, and only when asked for.
	if _, _, err := settings(envOf(map[string]string{"HAWKEYE_AGENT_KEY": key, "HAWKEYE_URL": "http://localhost:8080", "HAWKEYE_AGENT_ALLOW_HTTP": "1"})); err != nil {
		t.Fatalf("development URL: %v", err)
	}
}

func TestLocalAddr(t *testing.T) {
	for in, want := range map[string]string{":9300": "127.0.0.1:9300", "0.0.0.0:9300": "127.0.0.1:9300", "127.0.0.1:9300": "127.0.0.1:9300",
		"[::]:9300": "127.0.0.1:9300", "10.0.0.2:9300": "10.0.0.2:9300"} {
		if got := localAddr(in); got != want {
			t.Errorf("localAddr(%q) = %q, want %q", in, got, want)
		}
	}
}
