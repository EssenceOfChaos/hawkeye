package checkly

import (
	"bytes"
	"encoding/json"
)

// Account is everything an import reads, as Checkly's API returns it. Field names are Checkly's; only what the mapping uses is typed
// (docs/plan-checkly-import.md, "What maps to what"). Values here can be credentials: basic auth passwords, locked variables and webhook
// addresses come back in plain text.
type Account struct {
	Plan        string            // "hobby", "starter", "team"; "" when it couldn't be read
	Addons      map[string]string // add-on ("communicate", "resolve") -> tier
	Checks      []Check
	Groups      []Group
	Variables   []Variable
	Channels    []Channel
	Maintenance []MaintenanceWindow
	StatusPages []StatusPage
	// Unreadable names the things whose fields had unexpected types: they are left out, and the preview says so.
	Unreadable []string
	// Refused names the lists the key may not read (the List constants).
	Refused []string
}

// The lists a key can be refused, as a sentence names them ("This key couldn't read your alert channels").
const (
	ListPlan        = "plan"
	ListGroups      = "check groups"
	ListVariables   = "variables"
	ListChannels    = "alert channels"
	ListMaintenance = "maintenance windows"
	ListStatusPages = "status pages"
)

// AccountRef is one of the accounts a key can see (GET /v1/accounts).
type AccountRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Check is one check with its group's settings already merged in (applyGroupSettings=true): locations, parallel runs, tags, request defaults,
// assertions and variables. Its group's scripts and whether the group is switched off are not merged: read those from the Group.
type Check struct {
	ID               string     `json:"id"`
	Name             string     `json:"name"`
	Type             string     `json:"checkType"`       // API, URL, TCP, DNS, SSL, ICMP, HEARTBEAT, BROWSER, MULTI_STEP, PLAYWRIGHT, ...
	Frequency        *int       `json:"frequency"`       // minutes; 0 means every FrequencyOffset seconds; nil for heartbeats
	FrequencyOffset  int        `json:"frequencyOffset"` // with a frequency of a minute or more, only when in the period it runs
	Activated        bool       `json:"activated"`
	Muted            bool       `json:"muted"`
	ShouldFail       bool       `json:"shouldFail"`
	Locations        []string   `json:"locations"`
	PrivateLocations []string   `json:"privateLocations"`
	RunParallel      bool       `json:"runParallel"` // every location each time; otherwise one location at a time, in turn
	Tags             []string   `json:"tags"`
	DegradedTime     int        `json:"degradedResponseTime"` // milliseconds
	MaxResponseTime  int        `json:"maxResponseTime"`      // milliseconds
	GroupID          *int64     `json:"groupId"`
	Variables        []Variable `json:"environmentVariables"` // its own, with its group's
	Request          *Request   `json:"request"`
	Heartbeat        *Heartbeat `json:"heartbeat"`
	scripts
}

// scripts are the setup and teardown scripts of a check or a group. Only whether there is one is kept, never its text.
type scripts struct {
	LocalSetup      present `json:"localSetupScript"`
	LocalTearDown   present `json:"localTearDownScript"`
	SetupSnippet    present `json:"setupSnippetId"`
	TearDownSnippet present `json:"tearDownSnippetId"`
}

// HasScript reports whether a script runs before or after the request.
func (s scripts) HasScript() bool {
	return bool(s.LocalSetup || s.LocalTearDown || s.SetupSnippet || s.TearDownSnippet)
}

// present is true when a field held something. The value itself is dropped while decoding.
type present bool

func (p *present) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	*p = present(!bytes.Equal(b, []byte("null")) && !bytes.Equal(b, []byte(`""`)))
	return nil
}

// Request is what a check sends. Which fields are set depends on the check's type.
type Request struct {
	// API and URL checks.
	Method          string      `json:"method"`
	URL             string      `json:"url"`
	Body            string      `json:"body"`
	BodyType        string      `json:"bodyType"` // JSON, FORM, RAW, GRAPHQL or NONE
	Headers         []KeyValue  `json:"headers"`
	QueryParameters []KeyValue  `json:"queryParameters"`
	BasicAuth       *BasicAuth  `json:"basicAuth"`
	FollowRedirects *bool       `json:"followRedirects"`
	SkipSSL         bool        `json:"skipSSL"`
	IPFamily        string      `json:"ipFamily"` // IPv4 or IPv6
	Assertions      []Assertion `json:"assertions"`

	Hostname   string     `json:"hostname"` // TCP and ICMP
	Port       int        `json:"port"`     // TCP, and a DNS check's name server
	Data       string     `json:"data"`     // TCP: what is sent once connected
	Query      string     `json:"query"`    // DNS
	NameServer string     `json:"nameServer"`
	RecordType string     `json:"recordType"`
	SSLConfig  *SSLConfig `json:"sslConfig"`
}

type SSLConfig struct {
	Hostname            string `json:"hostname"`
	Port                int    `json:"port"`
	SkipChainValidation bool   `json:"skipChainValidation"`
	// SecurityBaseline holds rules on TLS version, key size, ciphers and more. Only whether there are any matters: HawkEye has none.
	SecurityBaseline *struct {
		Enabled bool `json:"enabled"`
	} `json:"securityBaseline"`
}

// KeyValue is a header or a query parameter. Locked hides the value in Checkly's app; the API still returns it.
type KeyValue struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Locked bool   `json:"locked"`
}

type BasicAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Assertion is one condition of a check. All of a check's assertions must hold.
type Assertion struct {
	Source     string `json:"source"`     // STATUS_CODE, JSON_BODY, TEXT_BODY, HEADERS, RESPONSE_TIME; RESPONSE_CODE, TEXT_ANSWER, ... for DNS
	Property   string `json:"property"`   // the JSON path or header name
	Comparison string `json:"comparison"` // EQUALS, NOT_EQUALS, GREATER_THAN, CONTAINS, NOT_NULL, ...
	Target     text   `json:"target"`
	Regex      string `json:"regex"`

	unfilled bool // it uses a variable whose value can't be shown or isn't known, so its texts were taken out (fillIn)
}

// text is a string that may be written as a number or a boolean.
type text string

func (s *text) UnmarshalJSON(b []byte) error {
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return err
	}
	switch x := v.(type) {
	case nil:
		*s = ""
	case json.Number:
		*s = text(x)
	case bool:
		*s = text(bytes.TrimSpace(b))
	default:
		return json.Unmarshal(b, (*string)(s))
	}
	return nil
}

// Heartbeat is when a job is expected to ping: every Period, or on a cron Expression in Timezone.
type Heartbeat struct {
	Period     int    `json:"period"`
	PeriodUnit string `json:"periodUnit"` // seconds, minutes, hours or days
	Expression string `json:"expression"`
	Timezone   string `json:"timezone"`
	Grace      int    `json:"grace"`
	GraceUnit  string `json:"graceUnit"`
}

// Group is a check group (GET /v1/check-groups).
type Group struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Activated bool   `json:"activated"`
	Muted     bool   `json:"muted"`
	scripts
}

// Variable is an environment variable of the account, a group or a check. A secret's Value is nil: Checkly never returns it.
type Variable struct {
	Key    string  `json:"key"`
	Value  *string `json:"value"`
	Locked bool    `json:"locked"`
	Secret bool    `json:"secret"`
}

// Channel is an alert channel (GET /v1/alert-channels).
type Channel struct {
	ID            int64          `json:"id"`
	Type          string         `json:"type"` // EMAIL, SLACK, SLACK_APP, WEBHOOK, SMS, CALL, PAGERDUTY or OPSGENIE
	Config        ChannelConfig  `json:"config"`
	Subscriptions []Subscription `json:"subscriptions"`
	SendFailure   *bool          `json:"sendFailure"`
	SendRecovery  *bool          `json:"sendRecovery"`
}

type ChannelConfig struct {
	Address     string `json:"address"` // EMAIL: one, or several separated by commas
	Name        string `json:"name"`
	URL         string `json:"url"` // SLACK and WEBHOOK: a secret
	Channel     string `json:"channel"`
	ServiceKey  string `json:"serviceKey"` // PAGERDUTY: a secret
	ServiceName string `json:"serviceName"`
}

// Subscription links a channel to a check or to a group.
type Subscription struct {
	CheckID   *string `json:"checkId"`
	GroupID   *int64  `json:"groupId"`
	Activated bool    `json:"activated"`
}

// MaintenanceWindow is a planned window (GET /v1/maintenance-windows). It pauses the checks that have one of Tags, or every check when
// PauseAllChecks is set, and silences the alerts of those with one of SilenceAlertsTags, or all. HawkEye's windows do the latter.
type MaintenanceWindow struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Tags           []string `json:"tags"`
	StartsAt       string   `json:"startsAt"`
	EndsAt         string   `json:"endsAt"`
	RepeatInterval int      `json:"repeatInterval"`
	RepeatUnit     string   `json:"repeatUnit"` // DAY, WEEK or MONTH; "" when it doesn't repeat
	RepeatCron     string   `json:"repeatCron"`
	RepeatEndsAt   string   `json:"repeatEndsAt"`
	Timezone       string   `json:"timezone"`
	PauseAllChecks bool     `json:"pauseAllChecks"`

	SilenceAlertsTags []string `json:"silenceAlertsTags"`
	SilenceAllAlerts  bool     `json:"silenceAllAlerts"`
}

// StatusPage is a public status page (GET /v1/status-pages). It lists services, which have no link to checks.
type StatusPage struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	CustomDomain string `json:"customDomain"`
}
