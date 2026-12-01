package monitors_test

import (
	"strings"
	"testing"

	"hawkeye/internal/monitors"
)

func TestTCPHostPortSplitting(t *testing.T) {
	ok := []struct {
		in   string
		host string
		port int
	}{
		{"db.example.com", "db.example.com", 0},
		{"db.example.com:5432", "db.example.com", 5432},
		{" tcp://DB.example.com:5432/ ", "db.example.com", 5432},
		{"https://db.example.com", "db.example.com", 0},
		{"http://db.example.com:8080", "db.example.com", 8080},
		{"db.example.com.", "db.example.com", 0},
		{"93.184.216.34", "93.184.216.34", 0},
		{"93.184.216.34:25565", "93.184.216.34", 25565},
	}
	for _, c := range ok {
		host, port, reason := monitors.ParseTCPHost(c.in)
		if reason != "" || host != c.host || port != c.port {
			t.Errorf("%q: got (%q, %d, %q), want (%q, %d)", c.in, host, port, reason, c.host, c.port)
		}
	}

	bad := []struct{ in, want string }{
		{"[2001:db8::1]:22", "IPv6 addresses aren't supported yet"},
		{"2001:db8::1", "IPv6 addresses aren't supported yet"},
		{"tcp://[2606:4700::1]", "IPv6 addresses aren't supported yet"},
		{"10.0.0.5", "public"},
		{"127.0.0.1:22", "public"},
		{"100.64.0.1", "public"},
		{"user@db.example.com", "credentials"},
		{"tcp://user:pw@db.example.com:22", "credentials"},
		{"db.example.com/admin", "path"},
		{"https://db.example.com/x?y=1", "path"},
		{"ftp://db.example.com", "host"},
		{"localhost", ""},
		{"db.local", ""},
		{"db.internal", ""},
		{"db", ""},
		{"", ""},
		{"db.example.com:0", "port"},
		{"db.example.com:70000", "port"},
	}
	for _, c := range bad {
		host, port, reason := monitors.ParseTCPHost(c.in)
		if reason == "" {
			t.Errorf("%q: accepted as (%q, %d)", c.in, host, port)
			continue
		}
		if !strings.Contains(reason, c.want) {
			t.Errorf("%q: reason %q, want it to mention %q", c.in, reason, c.want)
		}
	}
}
