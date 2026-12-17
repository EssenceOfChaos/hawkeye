// Package agentproto is what a private location's agent (cmd/agent) and HawkEye's agent API (internal/agentapi) send each other
// (docs/plan-private-locations.md). Changes are additive only: the server keeps accepting the last two minor versions of the agent.
package agentproto

import (
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/checks"
	"hawkeye/internal/checkspec"
)

// Version is the protocol version this build speaks; an agent sends it on every request.
const Version = "1.0"

// Request headers every agent request carries besides Authorization: Bearer hka_….
const (
	HeaderVersion      = "HawkEye-Agent-Version"      // the agent's own version, such as "1.0.3"
	HeaderCapabilities = "HawkEye-Agent-Capabilities" // the check kinds it can run, comma-separated (checkspec.KindHTTP, …)
	HeaderHostname     = "HawkEye-Agent-Hostname"     // the agent host's name, shown to the customer
)

// Paths, under the API's base URL.
const (
	PathClaim   = "/api/v1/agent/claim"
	PathResults = "/api/v1/agent/results"
	PathConfig  = "/api/v1/agent/config"
)

// ClaimRequest asks for up to Max jobs, waiting up to WaitSeconds (a long poll) when none is due.
type ClaimRequest struct {
	Max         int `json:"max"`
	WaitSeconds int `json:"wait_seconds"`
}

// Job is one check to run. Attempt identifies this lease: a result is accepted only while the lease it names is still this location's.
// Spec holds the monitor's credentials: the agent keeps it in memory and never logs it.
type Job struct {
	ID        int64          `json:"id"`
	Attempt   int            `json:"attempt"`
	MonitorID uuid.UUID      `json:"monitor_id"`
	Recheck   bool           `json:"recheck"`
	Lease     time.Time      `json:"lease_until"`
	Spec      checkspec.Spec `json:"spec"`
}

type ClaimResponse struct {
	Jobs []Job `json:"jobs"`
}

// ResultsRequest reports finished jobs.
type ResultsRequest struct {
	Results []Report `json:"results"`
}

type Report struct {
	JobID   int64  `json:"job_id"`
	Attempt int    `json:"attempt"`
	Result  Result `json:"result"`
}

// Why a report was not recorded.
const (
	RejectStaleLease = "stale_lease" // the lease expired or another agent of the location took the job; the result is dropped, as for our workers
	RejectInvalid    = "invalid"     // the result was malformed
)

type ResultsResponse struct {
	Recorded int         `json:"recorded"`
	Rejected []Rejection `json:"rejected"`
}

type Rejection struct {
	JobID  int64  `json:"job_id"`
	Reason string `json:"reason"`
}

// Config is what the server asks of agents. The agent reads it on start and hourly.
type Config struct {
	MinVersion  string `json:"min_version"`
	MaxJobs     int    `json:"max_jobs"`     // the most a claim returns
	WaitSeconds int    `json:"wait_seconds"` // the longest long poll
	MaxResults  int    `json:"max_results"`  // the most results in one report
}

// Result is a check's result as it travels: checks.Result, plus what a multi-step check's steps keep out of JSON elsewhere (their response
// facts for failure snapshots, and their requests and span IDs for OTLP export).
type Result struct {
	checks.Result
	StepDetails []StepDetail `json:"step_details,omitempty"`
}

type StepDetail struct {
	Facts     *checks.ResponseFacts `json:"facts,omitempty"`
	StartedAt time.Time             `json:"started_at"`
	Method    string                `json:"method,omitempty"`
	Host      string                `json:"host,omitempty"`
	Path      string                `json:"path,omitempty"`
	SpanID    string                `json:"span_id,omitempty"`
}

// Wrap makes a Result to send.
func Wrap(r checks.Result) Result {
	out := Result{Result: r}
	for _, st := range r.Steps {
		out.StepDetails = append(out.StepDetails, StepDetail{Facts: st.Facts, StartedAt: st.StartedAt, Method: st.Method, Host: st.Host,
			Path: st.Path, SpanID: st.SpanID})
	}
	return out
}

// Unwrap returns the checks.Result a received Result describes.
func (r Result) Unwrap() checks.Result {
	out := r.Result
	out.Steps = append([]checks.StepOutcome(nil), r.Result.Steps...)
	for i := range out.Steps {
		if i >= len(r.StepDetails) {
			break
		}
		d := r.StepDetails[i]
		out.Steps[i].Facts, out.Steps[i].StartedAt, out.Steps[i].Method, out.Steps[i].Host, out.Steps[i].Path, out.Steps[i].SpanID =
			d.Facts, d.StartedAt, d.Method, d.Host, d.Path, d.SpanID
	}
	return out
}
