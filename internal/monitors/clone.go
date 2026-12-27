package monitors

import (
	"context"
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/google/uuid"
)

const cloneSuffix = " (copy)"

// cloneName is the name of a monitor's copy: the name and " (copy)", cut so the whole fits the 100-character limit without splitting a
// character.
func cloneName(name string) string {
	room := 100 - utf8.RuneCountInString(cloneSuffix)
	if utf8.RuneCountInString(name) > room {
		name = string([]rune(name)[:room])
	}
	return name + cloneSuffix
}

// Clone makes a paused copy of one of the organization's monitors, with every setting, its tags (so the same alert routing) and its secrets,
// sealed again for the copy. It goes through Create, so the plan's limits apply. History, incidents, status pages, client links, the badge,
// maintenance windows and the stats reset aren't copied; a heartbeat gets its own ping address.
func (s *Service) Clone(ctx context.Context, orgID, id uuid.UUID) (Monitor, error) {
	src, err := s.Get(ctx, orgID, id)
	if err != nil {
		return Monitor{}, err
	}
	in, err := s.cloneInput(ctx, src)
	if err != nil {
		return Monitor{}, err
	}
	return s.Create(ctx, orgID, in)
}

// cloneInput is the CreateInput that recreates src, with its secrets opened. Each kind gets only the fields it accepts.
func (s *Service) cloneInput(ctx context.Context, src Monitor) (CreateInput, error) {
	in := CreateInput{Type: src.Type, Name: cloneName(src.Name), Paused: true, Regions: slices.Clone(src.Regions),
		PrivateLocationIDs: slices.Clone(src.PrivateLocationIDs), Recheck: &src.Recheck, RepeatSafe: &src.RepeatSafe,
		AlertDelayMinutes: &src.AlertDelayMinutes, QuietHours: src.QuietHours, FlapSuppression: &src.FlapSuppression}
	for _, tag := range src.Tags {
		in.TagIDs = append(in.TagIDs, tag.ID)
	}
	interval := src.CheckIntervalSeconds
	switch src.Type {
	case TypeHeartbeat:
		hb := src.Heartbeat
		in.GraceSeconds, in.Schedule, in.Timezone, in.MaxRunSeconds = &hb.GraceSeconds, hb.Schedule, hb.Timezone, hb.MaxRunSeconds
		if hb.Schedule == nil {
			in.CheckIntervalSeconds = &interval
		}
		return in, nil
	case TypeDNS:
		in.URL, in.CheckIntervalSeconds = src.URL, &interval
		in.DNSRecordType, in.DNSExpected = &src.DNS.RecordType, src.DNS.Expected
		in.DNSChangeAlerts, in.DNSChangeStrict = &src.DNS.ChangeAlerts, &src.DNS.ChangeStrict
		return in, nil
	case TypeTCP:
		timeout := src.TimeoutSeconds
		in.URL, in.TCPPort, in.CheckIntervalSeconds, in.TimeoutSeconds = src.URL, &src.TCP.Port, &interval, &timeout
		return in, nil
	case TypeWorkflow:
		return s.cloneWorkflow(ctx, src, in, interval)
	}
	timeout, method := src.TimeoutSeconds, src.Method
	in.URL, in.Method, in.CheckIntervalSeconds, in.TimeoutSeconds = src.URL, &method, &interval, &timeout
	in.ExpectedStatusCodes = slices.Clone([]string(src.ExpectedStatusCodes))
	in.Headers, in.Body, in.Assertions = slices.Clone(src.Headers), src.Body, slices.Clone(src.Assertions)
	if src.GraphQL != nil {
		in.Body, in.GraphQL = nil, src.GraphQL.input()
	}
	in.SlowThresholdMs, in.SlowChecks, in.SlowUsual = src.SlowThresholdMs, &src.SlowChecks, &src.SlowUsual
	in.TraceContext, in.TraceURL, in.CaptureFailureBody = &src.TraceContext, src.TraceURL, &src.CaptureFailureBody
	if src.Auth.Type != "" && src.Auth.Type != "none" {
		var sealed string
		if err := s.pool.QueryRow(ctx, `SELECT COALESCE(auth_secret, '') FROM monitors WHERE id = $1`, src.ID).Scan(&sealed); err != nil {
			return CreateInput{}, err
		}
		secret, err := s.openSecret(sealed, src.ID.String())
		if err != nil {
			return CreateInput{}, err
		}
		in.Auth = &AuthInput{Type: src.Auth.Type, Username: src.Auth.Username, HeaderName: src.Auth.HeaderName, Secret: &secret}
	}
	return in, nil
}

func (s *Service) cloneWorkflow(ctx context.Context, src Monitor, in CreateInput, interval int) (CreateInput, error) {
	w, err := loadWorkflow(ctx, s.pool, src.ID)
	if err != nil {
		return CreateInput{}, err
	}
	in.CheckIntervalSeconds, in.Cookies = &interval, &w.cookies
	in.TraceContext, in.TraceURL = &src.TraceContext, src.TraceURL
	for i, st := range w.steps {
		step := st.input()
		if w.stepSecrets[i] != "" {
			secret, err := s.openSecret(w.stepSecrets[i], stepAAD(src.ID))
			if err != nil {
				return CreateInput{}, err
			}
			step.Auth.Secret = &secret
		}
		in.Steps = append(in.Steps, step)
	}
	for name, sealed := range w.secrets {
		if sealed == "" { // declared, not entered yet: still to be entered on the copy
			in.SecretNames = append(in.SecretNames, name)
			continue
		}
		v, err := s.openSecret(sealed, secretAAD(src.ID, name))
		if err != nil {
			return CreateInput{}, err
		}
		if in.Secrets == nil {
			in.Secrets = map[string]*string{}
		}
		in.Secrets[name] = &v
	}
	slices.Sort(in.SecretNames)
	return in, nil
}

// openSecret reads a stored credential sealed with context; an empty one stays empty.
func (s *Service) openSecret(sealed, context string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	v, err := s.box.Open(sealed, context)
	if err != nil {
		return "", fmt.Errorf("read a credential to copy: %w", err)
	}
	return v, nil
}
