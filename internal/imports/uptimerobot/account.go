package uptimerobot

import "encoding/json"

// Account is everything an import reads, as UptimeRobot's v3 API returns it. Field names are UptimeRobot's; only what the mapping uses is
// typed (docs/plan-uptimerobot-import.md, "What maps to what").
type Account struct {
	User         User
	Monitors     []Monitor
	Contacts     []Contact
	Integrations []Integration
	Maintenance  []MaintenanceWindow
	StatusPages  []StatusPage
	Groups       []Group
	Tags         []Tag
	// Unreadable names the monitors whose fields had unexpected types: they are left out, and the preview says so.
	Unreadable []string
}

// User is the account's owner and plan (GET /user/me).
type User struct {
	MonitorLimit       int          `json:"monitorLimit"`
	MonitorsCount      int          `json:"monitorsCount"`
	ActiveSubscription Subscription `json:"activeSubscription"`
}

// Subscription is the account's plan. Plan is a display name UptimeRobot may rename (Enterprise became Scale), so it is only ever read with
// MonitorLimit (prices.go). Status has no values listed in UptimeRobot's spec. It is read only to compare prices, so a shape we don't expect
// leaves it empty instead of failing the import.
type Subscription struct {
	Plan         string `json:"plan"`
	MonitorLimit int    `json:"monitorLimit"`
	Status       string `json:"status"`
}

func (s *Subscription) UnmarshalJSON(b []byte) error {
	type plain Subscription
	var p plain
	if json.Unmarshal(b, &p) == nil {
		*s = Subscription(p)
	}
	return nil
}

type Monitor struct {
	ID                        int64             `json:"id"`
	FriendlyName              string            `json:"friendlyName"`
	Type                      string            `json:"type"` // HTTP, KEYWORD, PING, PORT, HEARTBEAT, DNS, API, UDP, ...
	URL                       string            `json:"url"`
	Status                    string            `json:"status"` // UP, DOWN, PAUSED, ...
	Interval                  int               `json:"interval"`
	Timeout                   int               `json:"timeout"`
	GracePeriod               int               `json:"gracePeriod"`
	HTTPMethodType            *string           `json:"httpMethodType"`
	AuthType                  string            `json:"authType"`
	HTTPUsername              string            `json:"httpUsername"`
	HTTPPassword              string            `json:"httpPassword"`
	CustomHTTPHeaders         map[string]string `json:"customHttpHeaders"`
	PostValueType             *string           `json:"postValueType"`
	PostValueData             json.RawMessage   `json:"postValueData"`
	SuccessHTTPResponseCodes  []string          `json:"successHttpResponseCodes"`
	FollowRedirections        bool              `json:"followRedirections"`
	CheckSSLErrors            bool              `json:"checkSSLErrors"`
	SSLExpirationReminder     bool              `json:"sslExpirationReminder"`
	DomainExpirationReminder  bool              `json:"domainExpirationReminder"`
	KeywordType               *string           `json:"keywordType"` // ALERT_EXISTS or ALERT_NOT_EXISTS
	KeywordValue              string            `json:"keywordValue"`
	KeywordCaseType           int               `json:"keywordCaseType"` // 1: not case sensitive
	Port                      *int              `json:"port"`
	PortAlertCondition        *string           `json:"portAlertCondition"` // CLOSED or OPEN
	ResponseTimeThreshold     int               `json:"responseTimeThreshold"`
	ResponseTimeThresholdMode string            `json:"responseTimeThresholdMode"` // off, manual, auto
	GroupID                   int64             `json:"groupId"`
	Tags                      []Tag             `json:"tags"`
	AssignedAlertContacts     []AssignedContact `json:"assignedAlertContacts"`
	HeartbeatURL              *string           `json:"heartbeatUrl"`
	Config                    json.RawMessage   `json:"config"` // DNS records, API assertions, SSL reminder days: read with config()
	CustomFields              json.RawMessage   `json:"customFields"`
}

// Config is what a monitor's config holds, by type (the spec's DnsMonitorConfigDto, ApiMonitorConfigDto, HttpKeywordMonitorConfigDto).
type Config struct {
	DNSRecords              map[string][]string `json:"dnsRecords"` // record type -> expected values
	APIAssertions           *APIAssertions      `json:"apiAssertions"`
	SSLExpirationPeriodDays []int               `json:"sslExpirationPeriodDays"`
}

type APIAssertions struct {
	Logic  string `json:"logic"` // AND or OR
	Checks []struct {
		Property   string `json:"property"`
		Comparison string `json:"comparison"`
		Target     any    `json:"target"`
	} `json:"checks"`
}

// config reads the monitor's config; null is an empty one.
func (m Monitor) config() (Config, error) {
	var c Config
	if len(m.Config) == 0 || string(m.Config) == "null" {
		return c, nil
	}
	err := json.Unmarshal(m.Config, &c)
	return c, err
}

// AssignedContact is an alert contact on a monitor: threshold is minutes before alerting, recurrence minutes between repeats (0: none).
type AssignedContact struct {
	AlertContactID int64 `json:"alertContactId"`
	Threshold      int   `json:"threshold"`
	Recurrence     int   `json:"recurrence"`
}

// ignoredMonitorFields are returned by the API and deliberately not read: state, history and UptimeRobot's own settings.
var ignoredMonitorFields = []string{"apiKey", "autoThresholds", "createDateTime", "currentStateDuration", "domainExpireDate", "lastDayUptimes",
	"lastIncident", "lastIncidentId", "maintenanceWindows", "psps", "regionalData", "sslBrand", "sslExpiryDateTime", "userId"}

// Contact is a personal alert contact: Email, ProSms, Voice and the like (GET /alert-contacts).
type Contact struct {
	ID           int64   `json:"id"`
	Type         string  `json:"type"`
	Status       string  `json:"status"` // Active or NotActivated
	Value        string  `json:"value"`
	FriendlyName *string `json:"friendlyName"`
}

// Integration is Slack, Teams, a webhook and the rest (GET /integrations, the spec's IntegrationDto). Value is the webhook address or, for
// PagerDuty, the integration key.
type Integration struct {
	ID            int64             `json:"id"`
	Type          string            `json:"type"` // Slack, MSTeams, Discord, Pagerduty, Webhook, Telegram, Mattermost, Zapier, ...
	Status        string            `json:"status"`
	FriendlyName  string            `json:"friendlyName"`
	Value         string            `json:"value"`
	CustomHeaders map[string]string `json:"customHeaders"`
}

// MaintenanceWindow is a planned window (GET /maintenance-windows, paid UptimeRobot plans only; the spec's MaintenanceWindowDto). Date is
// YYYY-MM-DD and Time HH:mm:ss, in a time zone the API doesn't state. Days: 1 (Monday) to 7 for weekly windows, days of the month for
// monthly ones.
type MaintenanceWindow struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Interval        string  `json:"interval"` // once, daily, weekly, monthly
	Date            *string `json:"date"`
	Time            string  `json:"time"`
	Duration        int     `json:"duration"` // minutes
	AutoAddMonitors bool    `json:"autoAddMonitors"`
	MonitorIDs      []int64 `json:"monitorIds"`
	Days            []int   `json:"days"`
	Status          string  `json:"status"` // active or paused
}

// StatusPage is a public status page (GET /psps). MonitorIDs [0] means every monitor.
type StatusPage struct {
	ID            int64   `json:"id"`
	FriendlyName  string  `json:"friendlyName"`
	MonitorIDs    []int64 `json:"monitorIds"`
	CustomDomain  *string `json:"customDomain"`
	IsPasswordSet bool    `json:"isPasswordSet"`
	Logo          *string `json:"logo"`
	Subscription  bool    `json:"subscription"`
	Status        string  `json:"status"`
}

type Group struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Tag struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}
