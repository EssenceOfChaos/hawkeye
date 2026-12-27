package imports_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"hawkeye/internal/imports"
	"hawkeye/internal/monitors"
)

func TestEveryReasonIsListed(t *testing.T) {
	// The reason codes in docs/plan-uptimerobot-import.md, "Counting what doesn't move", then those Checkly adds (docs/plan-checkly-import.md).
	spec := []string{"ping", "port_not_supported", "port_needs_plan", "port_alert_when_open", "dns_record_type", "monitor_type_udp",
		"monitor_type_visual", "monitor_type_third_party", "api_assertions", "digest_auth", "method_query", "status_code_list", "keyword_case",
		"interval_below_plan", "timeout_capped", "redirects_off", "ssl_errors_ignored", "ssl_reminder_days", "alert_recurrence",
		"contact_sms_voice_app", "contact_telegram", "contact_integration", "webhook_payload", "maintenance_monthly", "maintenance_needs_plan",
		"status_page_password", "status_page_subscribers", "status_page_logo", "over_monitor_limit", "over_status_page_limit", "url_refused", "over_destination_limit",
		"write_interval", "monitor_type_browser", "monitor_type_multistep", "monitor_type_other", "ssl_check", "check_script", "should_fail",
		"assertion_dropped", "assertions_all_dropped", "secret_variable", "unknown_variable", "private_location", "location_far", "contact_sms_phone",
		"status_page_services"}
	if len(spec) != 47 {
		t.Fatalf("the specs list 47 codes, the test %d", len(spec))
	}
	for _, r := range spec {
		if !imports.Reason(r).Valid() {
			t.Errorf("%s is not listed", r)
		}
	}
	if imports.Reason("nope").Valid() || imports.Reason("").Valid() {
		t.Error("an unlisted or empty reason is valid")
	}
	if len(imports.Reasons) != len(spec) {
		t.Errorf("%d reasons listed, the spec has %d", len(imports.Reasons), len(spec))
	}
}

func TestAskGroupsByReason(t *testing.T) {
	p := imports.Preview{Items: []imports.Item{
		{Ref: "ur:monitor:1", Outcome: imports.OutcomeAsIs},
		{Ref: "ur:monitor:2", Outcome: imports.OutcomeChanged},
		{Ref: "ur:monitor:3", Outcome: imports.OutcomeAsIs},
	}}
	p.Ask(imports.ReasonPing, "ur:monitor:1", "2 ping monitors: HawkEye doesn't send pings.", "Check their websites instead")
	p.Ask(imports.ReasonDigestAuth, "ur:monitor:3", "1 monitor uses digest authentication.", "Move it without the password")
	p.Ask(imports.ReasonPing, "ur:monitor:2", "2 ping monitors: HawkEye doesn't send pings.", "Check their websites instead")

	if len(p.Questions) != 2 {
		t.Fatalf("questions: %+v", p.Questions)
	}
	q := p.Questions[0]
	if q.ID != "q1" || q.Reason != imports.ReasonPing || !reflect.DeepEqual(q.About, []string{"ur:monitor:1", "ur:monitor:2"}) {
		t.Errorf("first question: %+v", q)
	}
	want := []imports.Option{{Value: imports.OptionMove, Label: "Check their websites instead", Recommended: true}, {Value: imports.OptionSkip, Label: "Leave them out"}}
	if !reflect.DeepEqual(q.Options, want) {
		t.Errorf("options: %+v", q.Options)
	}
	if p.Questions[1].ID != "q2" || p.Questions[1].Options[1].Label != "Leave it out" {
		t.Errorf("second question: %+v", p.Questions[1])
	}
	for _, it := range p.Items {
		if it.Outcome != imports.OutcomeAsk {
			t.Errorf("%s: %s, want ask", it.Ref, it.Outcome)
		}
	}
}

func TestPreviewJSONHasNoSecrets(t *testing.T) {
	if _, ok := reflect.TypeOf(imports.Preview{}).FieldByName("Secrets"); ok {
		t.Fatal("the preview must not carry the secrets")
	}
	p := imports.Preview{Source: "uptimerobot", Items: []imports.Item{{
		Ref: "ur:monitor:1", Kind: imports.KindMonitor, Outcome: imports.OutcomeAsIs,
		Monitor: &imports.MonitorDraft{Input: monitors.CreateInput{Name: "Shop", URL: "https://example.com",
			Auth: &monitors.AuthInput{Type: "basic", Username: "admin"}}, HasSecret: true},
	}}}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"secret":null`) || strings.Count(s, `"secret":`) != 1 {
		t.Errorf("the auth secret must be null: %s", s)
	}
}
