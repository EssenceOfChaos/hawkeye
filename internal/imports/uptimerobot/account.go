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
}

// User is the account's owner and plan (GET /user/me).
type User struct {
	MonitorLimit  int `json:"monitorLimit"`
	MonitorsCount int `json:"monitorsCount"`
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
	SSLExpirationPeriodDays   []int             `json:"sslExpirationPeriodDays"`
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
	Config                    json.RawMessage   `json:"config"` // DNS records, API assertions
	CustomFields              json.RawMessage   `json:"customFields"`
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

// Integration is Slack, Teams, a webhook and the rest (GET /integrations). Task 4 of the build plan fills it from the published spec.
type Integration struct {
	ID           int64  `json:"id"`
	Type         string `json:"type"`
	FriendlyName string `json:"friendlyName"`
	Value        string `json:"value"`
}

// MaintenanceWindow is a planned window (GET /maintenance-windows, paid UptimeRobot plans only).
type MaintenanceWindow struct {
	ID           int64  `json:"id"`
	FriendlyName string `json:"friendlyName"`
	Type         string `json:"type"`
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
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
