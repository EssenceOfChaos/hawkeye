package imports

// Reason says why something doesn't move 1:1 from another service: a question asked, a change made or a thing left behind. The import counts
// them (docs/plan-uptimerobot-import.md, "Counting what doesn't move") to choose which gaps to close next, so they are a fixed list: a new one
// is added here with a test, never written as free text.
type Reason string

const (
	ReasonPing                 Reason = "ping"
	ReasonPortNotSupported     Reason = "port_not_supported"
	ReasonPortNeedsPlan        Reason = "port_needs_plan"
	ReasonPortAlertWhenOpen    Reason = "port_alert_when_open"
	ReasonDNSRecordType        Reason = "dns_record_type"
	ReasonMonitorTypeUDP       Reason = "monitor_type_udp"
	ReasonMonitorTypeVisual    Reason = "monitor_type_visual"
	ReasonMonitorTypeThirdPty  Reason = "monitor_type_third_party"
	ReasonAPIAssertions        Reason = "api_assertions"
	ReasonDigestAuth           Reason = "digest_auth"
	ReasonMethodQuery          Reason = "method_query"
	ReasonStatusCodeList       Reason = "status_code_list"
	ReasonKeywordCase          Reason = "keyword_case"
	ReasonIntervalBelowPlan    Reason = "interval_below_plan"
	ReasonTimeoutCapped        Reason = "timeout_capped"
	ReasonRedirectsOff         Reason = "redirects_off"
	ReasonSSLErrorsIgnored     Reason = "ssl_errors_ignored"
	ReasonSSLReminderDays      Reason = "ssl_reminder_days"
	ReasonAlertRecurrence      Reason = "alert_recurrence"
	ReasonContactSMSVoiceApp   Reason = "contact_sms_voice_app"
	ReasonContactTelegram      Reason = "contact_telegram"
	ReasonContactIntegration   Reason = "contact_integration"
	ReasonWebhookPayload       Reason = "webhook_payload"
	ReasonMaintenanceMonthly   Reason = "maintenance_monthly"
	ReasonMaintenanceNeedsPlan Reason = "maintenance_needs_plan"
	ReasonStatusPagePassword   Reason = "status_page_password"
	ReasonStatusPageSubs       Reason = "status_page_subscribers"
	ReasonStatusPageLogo       Reason = "status_page_logo"
	ReasonOverMonitorLimit     Reason = "over_monitor_limit"
	ReasonOverStatusPageLimit  Reason = "over_status_page_limit"
	ReasonOverDestinationLimit Reason = "over_destination_limit"
	ReasonURLRefused           Reason = "url_refused"
)

// Reasons is every reason, in the order the plan lists them.
var Reasons = []Reason{ReasonPing, ReasonPortNotSupported, ReasonPortNeedsPlan, ReasonPortAlertWhenOpen, ReasonDNSRecordType,
	ReasonMonitorTypeUDP, ReasonMonitorTypeVisual, ReasonMonitorTypeThirdPty, ReasonAPIAssertions, ReasonDigestAuth, ReasonMethodQuery,
	ReasonStatusCodeList, ReasonKeywordCase, ReasonIntervalBelowPlan, ReasonTimeoutCapped, ReasonRedirectsOff, ReasonSSLErrorsIgnored,
	ReasonSSLReminderDays, ReasonAlertRecurrence, ReasonContactSMSVoiceApp, ReasonContactTelegram, ReasonContactIntegration,
	ReasonWebhookPayload, ReasonMaintenanceMonthly, ReasonMaintenanceNeedsPlan, ReasonStatusPagePassword, ReasonStatusPageSubs,
	ReasonStatusPageLogo, ReasonOverMonitorLimit, ReasonOverStatusPageLimit, ReasonURLRefused,
	ReasonOverDestinationLimit}

// Valid reports whether r is one of Reasons. The empty reason, used on changes and notes that aren't gaps, is not.
func (r Reason) Valid() bool {
	for _, x := range Reasons {
		if r == x {
			return true
		}
	}
	return false
}
