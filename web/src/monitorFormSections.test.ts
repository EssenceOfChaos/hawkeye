import { describe, expect, it } from 'vitest'
import type { Monitor } from './api'
import { sectionForField, sectionsForErrors, sectionsInUse } from './monitorFormSections'

const monitor = (o: Partial<Monitor>) => ({
  id: 'm', name: 'x', url: 'https://example.com', method: 'GET', expected_status_code: null, headers: [], body: null,
  auth: { type: 'none', secret_set: false }, assertions: [], slow_threshold_ms: null, recheck: 'auto', flap_suppression: true,
  alert_delay_minutes: 0, quiet_hours: null, trace_context: false, capture_failure_body: false, ...o,
}) as unknown as Monitor

describe('monitor form sections', () => {
  it('put each field error in its section', () => {
    expect(sectionForField('auth.secret')).toBe('request')
    expect(sectionForField('headers[0].name')).toBe('request')
    expect(sectionForField('assertions[2].value')).toBe('checks')
    expect(sectionForField('quiet_hours.start')).toBe('alerts')
    expect(sectionForField('slow_threshold_ms')).toBe('alerts')
    expect(sectionForField('capture_failure_body')).toBe('advanced')
    expect(sectionForField('url')).toBeNull() // always shown
    expect(sectionsForErrors({ name: 'x', 'auth.secret': 'y', 'headers[1].value': 'z', trace_context: 'w' })).toEqual(['request', 'advanced'])
  })

  it('open the sections a saved monitor uses', () => {
    expect(sectionsInUse(monitor({}))).toEqual([])
    expect(sectionsInUse(monitor({ auth: { type: 'bearer', secret_set: true } } as Partial<Monitor>))).toEqual(['request'])
    expect(sectionsInUse(monitor({ method: 'POST' }))).toEqual(['request'])
    expect(sectionsInUse(monitor({ expected_status_code: 200 }))).toEqual(['checks'])
    expect(sectionsInUse(monitor({ quiet_hours: { start: '22:00', end: '07:00', timezone: 'UTC' } }))).toEqual(['alerts'])
    expect(sectionsInUse(monitor({ recheck: 'off' }))).toEqual(['alerts'])
    expect(sectionsInUse(monitor({ flap_suppression: false }))).toEqual(['alerts'])
    expect(sectionsInUse(monitor({ type: 'heartbeat', recheck: 'off' } as Partial<Monitor>))).toEqual([]) // heartbeats are never re-checked
    expect(sectionsInUse(monitor({ type: 'dns', dns: { record_type: 'A', expected: null, change_alerts: true, change_strict: true } } as Partial<Monitor>))).toEqual(['alerts'])
    expect(sectionsInUse(monitor({ capture_failure_body: true, slow_threshold_ms: 800 }))).toEqual(['alerts', 'advanced'])
  })
})
