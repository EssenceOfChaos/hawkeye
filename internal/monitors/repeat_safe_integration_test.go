package monitors_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"hawkeye/internal/monitors"
	"hawkeye/internal/validation"
)

// intervalRefused reports whether err is a refusal of the check interval.
func intervalRefused(err error) bool {
	var ve *validation.Error
	return errors.As(err, &ve) && ve.Fields["check_interval_seconds"] != ""
}

func TestARequestSafeToRepeatMayRunEveryMinute(t *testing.T) {
	svc, _, org := setup(t, "agency", "active") // agency allows 30-second checks
	ctx := t.Context()
	post := func(in *monitors.CreateInput) { in.Method = strp("POST") }
	mutation := func(in *monitors.CreateInput) { in.GraphQL = &monitors.GraphQLInput{Query: "mutation { go }"} }
	steps := func(in *monitors.CreateInput) {
		in.Type, in.URL = monitors.TypeWorkflow, ""
		in.Steps = []monitors.StepInput{{Name: "Order", Method: "POST", URL: "https://example.com/orders"}}
	}
	for name, change := range map[string]func(*monitors.CreateInput){"POST": post, "a GraphQL mutation": mutation, "a multi-step check": steps} {
		create := func(safe *bool, secs *int) (monitors.Monitor, error) {
			in := newIn(name)
			change(&in)
			in.RepeatSafe, in.CheckIntervalSeconds = safe, secs
			return svc.Create(ctx, org, in)
		}
		yes, no := true, false
		if _, err := create(nil, new(60)); !intervalRefused(err) {
			t.Errorf("%s every minute without saying it is safe: %v", name, err)
		}
		if _, err := create(&no, new(60)); !intervalRefused(err) {
			t.Errorf("%s every minute, not safe: %v", name, err)
		}
		if _, err := create(&yes, new(30)); !intervalRefused(err) {
			t.Errorf("%s every 30 seconds: %v", name, err)
		}
		if m, err := create(&yes, nil); err != nil || m.CheckIntervalSeconds != 300 || !m.RepeatSafe {
			t.Errorf("%s: the default stays 5 minutes: %d %v %v", name, m.CheckIntervalSeconds, m.RepeatSafe, err)
		}
		m, err := create(&yes, new(60))
		if err != nil || m.CheckIntervalSeconds != 60 || !m.RepeatSafe {
			t.Errorf("%s every minute: %d %v %v", name, m.CheckIntervalSeconds, m.RepeatSafe, err)
			continue
		}
		if m, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{Name: strp("Renamed")}); err != nil || !m.RepeatSafe {
			t.Errorf("%s: a rename should keep it: %v %v", name, m.RepeatSafe, err)
		}
		if c, err := svc.Clone(ctx, org, m.ID); err != nil || !c.RepeatSafe || c.CheckIntervalSeconds != 60 {
			t.Errorf("%s: the copy: %d %v %v", name, c.CheckIntervalSeconds, c.RepeatSafe, err)
		}
		if _, err := svc.Update(ctx, org, m.ID, monitors.UpdateInput{RepeatSafe: &no}); !intervalRefused(err) {
			t.Errorf("%s: turned off while it runs every minute: %v", name, err)
		}
		if m, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{RepeatSafe: &no, CheckIntervalSeconds: new(300)}); err != nil || m.RepeatSafe {
			t.Errorf("%s: turned off and slowed: %v %v", name, m.RepeatSafe, err)
		}
	}
}

func TestRepeatSafeIsForgottenWithTheRequest(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	yes := true
	in := newIn("API")
	in.Method, in.RepeatSafe, in.CheckIntervalSeconds = strp("POST"), &yes, new(60)
	m, err := svc.Create(t.Context(), org, in)
	if err != nil {
		t.Fatal(err)
	}
	if m, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Method: strp("GET")}); err != nil || m.RepeatSafe {
		t.Fatalf("a GET has nothing to say it for: %v %v", m.RepeatSafe, err)
	}
	if _, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Method: strp("DELETE")}); !intervalRefused(err) {
		t.Fatalf("a different write used the old answer: %v", err)
	}
	dns := monitors.CreateInput{Type: monitors.TypeDNS, Name: "DNS", URL: "example.com", RepeatSafe: &yes}
	if m, err := svc.Create(t.Context(), org, dns); err != nil || m.RepeatSafe {
		t.Fatalf("a DNS lookup: %v %v", m.RepeatSafe, err)
	}
}

func TestFreeStaysAtFiveMinutes(t *testing.T) {
	svc, _, org := setup(t, "free", "active")
	yes := true
	in := newIn("API")
	in.Method, in.RepeatSafe, in.CheckIntervalSeconds = strp("POST"), &yes, new(60)
	if _, err := svc.Create(t.Context(), org, in); err == nil {
		t.Fatal("Free ran a POST every minute")
	}
}

func TestBulkIntervalFollowsRepeatSafe(t *testing.T) {
	svc, _, org := setup(t, "agency", "active")
	ctx, yes := t.Context(), true
	create := func(name string, safe *bool, workflow bool) uuid.UUID {
		t.Helper()
		in := newIn(name)
		in.Method, in.RepeatSafe = strp("POST"), safe
		if workflow {
			in.Type, in.URL, in.Method = monitors.TypeWorkflow, "", nil
			in.Steps = []monitors.StepInput{{Name: "Order", Method: "POST", URL: "https://example.com/orders"}}
		}
		m, err := svc.Create(ctx, org, in)
		if err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	set := func(ctx context.Context, secs int, ids ...uuid.UUID) error {
		_, err := svc.Bulk(ctx, org, monitors.BulkInput{MonitorIDs: ids, Action: monitors.BulkSetInterval, CheckIntervalSeconds: &secs})
		return err
	}
	safe, unsafe, steps, safeSteps := create("safe", &yes, false), create("unsafe", nil, false), create("steps", nil, true), create("safe steps", &yes, true)
	if err := set(ctx, 60, safe, safeSteps); err != nil {
		t.Errorf("safe ones every minute: %v", err)
	}
	if err := set(ctx, 30, safe); !intervalRefused(err) {
		t.Errorf("a safe one every 30 seconds: %v", err)
	}
	if err := set(ctx, 60, safe, unsafe); !intervalRefused(err) {
		t.Errorf("one that isn't safe: %v", err)
	}
	if err := set(ctx, 60, steps); !intervalRefused(err) {
		t.Errorf("a multi-step check that writes: %v", err)
	}
}
