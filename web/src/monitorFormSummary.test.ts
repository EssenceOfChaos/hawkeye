import { describe, expect, it } from 'vitest'
import { advancedSummary, alertsSummary, checksSummary, requestSummary } from './monitorFormSummary'

describe('monitor form summaries', () => {
  it('summarize the request', () => {
    expect(requestSummary({ method: 'GET', headers: 0, body: false, auth: 'none' })).toBe('GET, no authentication')
    expect(requestSummary({ method: 'POST', headers: 2, body: true, auth: 'bearer' })).toBe('POST, 2 headers, a body, bearer token')
    expect(requestSummary({ method: 'GET', headers: 1, body: false, auth: 'header' })).toBe('GET, 1 header, API key header')
  })

  it('summarize what counts as up, inviting a content check while there is none', () => {
    expect(checksSummary({ expected: '', pageChecks: 0, jsonChecks: 0 })).toBe('Any response below 400 · Also check the page shows the right content')
    expect(checksSummary({ expected: '200', pageChecks: 2, jsonChecks: 1 })).toBe('Status 200 · 2 page checks · 1 JSON check')
    expect(checksSummary({ expected: ' ', pageChecks: 1, jsonChecks: 0 })).toBe('Any response below 400 · 1 page check')
    expect(checksSummary({ expected: '2xx, 401,403', pageChecks: 0, jsonChecks: 1 })).toBe('Status 2xx, 401 or 403 · 1 JSON check')
  })

  it('summarize alerts', () => {
    expect(alertsSummary({ recheck: 'auto', delay: 0, slowMs: null, quiet: null, flap: true })).toBe('Re-checked before alerting, alerts at once, no slow-response alert')
    expect(alertsSummary({ recheck: 'off', delay: 10, slowMs: 1200, quiet: { start: '22:00', end: '07:00', timezone: 'UTC' }, flap: false }))
      .toBe('Not re-checked before alerting, alerts after 10 minutes, slow above 1,200 ms, quiet 22:00–07:00, every outage alerted while flapping')
    expect(alertsSummary({ recheck: 'auto', delay: 0, slowMs: null, slowUsual: true, quiet: null, flap: true }))
      .toBe('Re-checked before alerting, alerts at once, alert when slower than usual')
    expect(alertsSummary({ delay: 1, quiet: null, flap: true })).toBe('Alerts after 1 minute') // a heartbeat
    expect(alertsSummary({ dnsChange: { on: true, strict: false }, recheck: 'auto', delay: 0, quiet: null, flap: true }))
      .toBe('Change alerts on, re-checked before alerting, alerts at once')
    expect(alertsSummary({ dnsChange: { on: true, strict: true }, recheck: 'auto', delay: 0, quiet: null, flap: true }))
      .toBe('Change alerts on for any address, re-checked before alerting, alerts at once')
    expect(alertsSummary({ dnsChange: { on: false, strict: false }, recheck: 'off', delay: 5, quiet: null, flap: true }))
      .toBe('Change alerts off, not re-checked before alerting, alerts after 5 minutes')
  })

  it('summarize advanced settings', () => {
    expect(advancedSummary({ trace: false, captureBody: false })).toBe('Tracing off · Failure details not kept')
    expect(advancedSummary({ trace: true, captureBody: true })).toBe('Tracing on · Failure details kept')
    expect(advancedSummary({ captureBody: true })).toBe('Failure details kept')
  })
})
