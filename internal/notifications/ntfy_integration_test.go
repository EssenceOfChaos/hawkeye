package notifications_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"hawkeye/internal/notifications"
	"hawkeye/internal/testutil"
)

const ntfyToken = "tk_abcdefghijklmnopqrstuvwxyz012"

func TestCreateNtfySealsTheTopicAndTokenAndSendsATest(t *testing.T) {
	e := newEnv(t, 5)
	rcv := newReceiver(t, 200)
	svc := newService(t, e, rcv)

	st, secret, err := svc.CreateURL(t.Context(), e.org, "ntfy", "https://ntfy.example.com/hawkeye-ops-alerts", ntfyToken)
	if err != nil || !st.Verified || st.Channel != "ntfy" || st.Destination != "ntfy.example.com topic ending erts, with a token" || secret != "" {
		t.Fatalf("%+v %q %v", st, secret, err)
	}
	got := rcv.requests()
	if len(got) != 1 || got[0].Path != "/" || got[0].Header.Get("Authorization") != "Bearer "+ntfyToken {
		t.Fatalf("the test message is posted to the server's root with the token as a header: %+v", got)
	}
	var m map[string]any
	if err := json.Unmarshal(got[0].Body, &m); err != nil || m["topic"] != "hawkeye-ops-alerts" || m["title"] != "✅ HawkEye test alert" || m["priority"] != 3.0 {
		t.Fatalf("%s %v", got[0].Body, err)
	}
	var dest string
	e.pool.QueryRow(t.Context(), `SELECT destination FROM notification_settings WHERE id = $1`, st.ID).Scan(&dest)
	if !strings.HasPrefix(dest, "enc:v1:") || strings.Contains(dest, "hawkeye-ops-alerts") || strings.Contains(dest, ntfyToken) {
		t.Fatalf("the topic and token must be stored sealed: %q", dest)
	}
}

func TestARefusedNtfyTokenSaysWhatToCheckWithoutLeakingIt(t *testing.T) {
	e := newEnv(t, 5)
	for code, says := range map[int]string{401: "access token", 403: "reserved"} {
		svc := newService(t, e, newReceiver(t, code))
		_, _, err := svc.CreateURL(t.Context(), e.org, "ntfy", "hawkeye-ops-alerts", ntfyToken)
		if err == nil || !strings.Contains(err.Error(), says) || strings.Contains(err.Error(), ntfyToken) || strings.Contains(err.Error(), "hawkeye-ops-alerts") {
			t.Errorf("HTTP %d: %v", code, err)
		}
	}
}

func TestNtfyOutageIsSentUrgentAndItsRecoveryLow(t *testing.T) {
	e := newEnv(t, 5)
	rcv := newReceiver(t, 200)
	_, outage, _ := e.urlDelivery(t, "ntfy", "https://ntfy.sh/hawkeye-ops-alerts", "outage")
	d := dispatcher(e, &scriptedSender{}, notifications.DispatcherConfig{}).WithSecrets(testutil.SecretBox()).WithHTTPClient(rcv.client())
	if worked, err := d.ProcessOne(t.Context()); !worked || err != nil || e.row(t, outage).Status != "sent" {
		t.Fatalf("worked=%v err=%v %+v", worked, err, e.row(t, outage))
	}
	_, recovery, _ := e.urlDelivery(t, "ntfy", "https://ntfy.sh/hawkeye-other-alerts", "recovery")
	d.ProcessOne(t.Context())
	if e.row(t, recovery).Status != "sent" {
		t.Fatalf("%+v", e.row(t, recovery))
	}
	got := rcv.requests()
	var first, second map[string]any
	json.Unmarshal(got[0].Body, &first)
	json.Unmarshal(got[1].Body, &second)
	if len(got) != 2 || first["priority"] != 5.0 || !strings.Contains(first["title"].(string), "may be offline") || got[0].Header.Get("Authorization") != "" ||
		second["priority"] != 2.0 || !strings.Contains(second["title"].(string), "back online") {
		t.Fatalf("%v\n%v", first, second)
	}
}

func TestAnonymousNtfyShSendsArePacedButSelfHostedOnesAreNot(t *testing.T) {
	e := newEnv(t, 5)
	rcv := newReceiver(t, 200)
	d := dispatcher(e, &scriptedSender{}, notifications.DispatcherConfig{}).WithSecrets(testutil.SecretBox()).WithHTTPClient(rcv.client()).WithNtfyBurst(1)

	_, first, _ := e.urlDelivery(t, "ntfy", "https://ntfy.sh/hawkeye-alerts-one", "outage")
	d.ProcessOne(t.Context())
	_, second, _ := e.urlDelivery(t, "ntfy", "https://ntfy.sh/hawkeye-alerts-two", "outage")
	if worked, err := d.ProcessOne(t.Context()); !worked || err != nil {
		t.Fatalf("worked=%v err=%v", worked, err)
	}
	if e.row(t, first).Status != "sent" || len(rcv.requests()) != 1 {
		t.Fatalf("the first fits the burst: %+v", e.row(t, first))
	}
	r := e.row(t, second)
	var wait time.Duration
	e.pool.QueryRow(t.Context(), `SELECT next_attempt_at - now() FROM notification_deliveries WHERE id = $1`, second).Scan(&wait)
	if r.Status != "pending" || r.Attempts != 0 || r.LastErr != nil || wait < 30*time.Minute {
		t.Fatalf("the second waits for a turn without using an attempt: %+v, due in %v", r, wait)
	}

	_, selfHosted, _ := e.urlDelivery(t, "ntfy", "https://ntfy.example.com/hawkeye-alerts", "outage")
	_, withToken, _ := e.urlDelivery(t, "ntfy", "https://ntfy.sh/hawkeye-alerts-three?token="+ntfyToken, "outage")
	d.ProcessOne(t.Context())
	d.ProcessOne(t.Context())
	if e.row(t, selfHosted).Status != "sent" || e.row(t, withToken).Status != "sent" {
		t.Fatalf("self-hosted servers and posts with a token aren't paced: %+v %+v", e.row(t, selfHosted), e.row(t, withToken))
	}
}

func TestNtfyRateLimitIsRetriedAfterTheWaitItAsks(t *testing.T) {
	e := newEnv(t, 5)
	srv := newReceiver(t, http.StatusTooManyRequests)
	limited := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		resp, err := srv.client().Transport.RoundTrip(req)
		if err == nil {
			resp.Header.Set("Retry-After", "600")
		}
		return resp, err
	})}
	_, id, _ := e.urlDelivery(t, "ntfy", "https://ntfy.example.com/hawkeye-alerts", "outage")
	d := dispatcher(e, &scriptedSender{}, notifications.DispatcherConfig{MaxAttempts: 5}).WithSecrets(testutil.SecretBox()).WithHTTPClient(limited)
	d.ProcessOne(t.Context())
	r := e.row(t, id)
	var wait time.Duration
	e.pool.QueryRow(t.Context(), `SELECT next_attempt_at - now() FROM notification_deliveries WHERE id = $1`, id).Scan(&wait)
	if r.Status != "pending" || r.Attempts != 1 || wait < 9*time.Minute || wait > 10*time.Minute {
		t.Fatalf("a 429 is retried after its Retry-After: %+v, due in %v", r, wait)
	}
	if r.LastErr == nil || strings.Contains(*r.LastErr, "hawkeye-alerts") {
		t.Fatalf("the error is recorded without the topic: %v", r.LastErr)
	}
}

func TestTheSameNtfyTopicIsADuplicateAndIsNotStoredAsAPlainHash(t *testing.T) {
	e := newEnv(t, 5)
	svc := newService(t, e, newReceiver(t, 200))
	st, _, err := svc.CreateURL(t.Context(), e.org, "ntfy", "hawkeye-ops-alerts", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.CreateURL(t.Context(), e.org, "ntfy", "https://ntfy.sh/hawkeye-ops-alerts", ntfyToken); !errors.Is(err, notifications.ErrDuplicate) {
		t.Fatalf("the same topic with a token added is still the same destination: %v", err)
	}
	var fp string
	e.pool.QueryRow(t.Context(), `SELECT fingerprint FROM notification_settings WHERE id = $1`, st.ID).Scan(&fp)
	for _, v := range []string{"https://ntfy.sh/hawkeye-ops-alerts", "ntfy.sh/hawkeye-ops-alerts", "hawkeye-ops-alerts"} {
		if sum := sha256.Sum256([]byte(v)); fp == hex.EncodeToString(sum[:]) {
			t.Fatalf("the fingerprint is a plain hash of %q, so a short topic could be guessed from a database copy", v)
		}
	}
}
