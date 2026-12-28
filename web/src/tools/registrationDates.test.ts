import { describe, expect, it } from 'vitest'
import type { DomainReport } from '../api'
import { registrationDates } from './registrationDates'

const r = (extra: Partial<DomainReport>): DomainReport => ({ domain: 'example.com', checked_at: '2026-12-15T12:00:00Z', source: 'rdap', status: 'valid', registry_status: [], nameservers: [], created_at: '1995-08-14T04:00:00Z', updated_at: '2026-08-14T07:00:00Z', expires_at: '2027-08-13T04:00:00Z', ...extra })
const labels = (x: DomainReport) => registrationDates(x).map((d) => d.label)

describe('registrationDates', () => {
  it('puts the dates in order, with the check among them', () => {
    expect(labels(r({}))).toEqual(['Registered', 'Last changed', 'Checked', 'Expires'])
  })
  it('puts an expiry that has passed before the check', () => {
    expect(labels(r({ status: 'expired', expires_at: '2026-12-12T00:00:00Z' }))).toEqual(['Registered', 'Last changed', 'Expired', 'Checked'])
  })
  it('leaves out what the registry doesn’t publish, and draws nothing from the check alone', () => {
    expect(labels(r({ updated_at: undefined }))).toEqual(['Registered', 'Checked', 'Expires'])
    expect(labels(r({ created_at: undefined, updated_at: undefined, expires_at: undefined }))).toEqual([])
  })
})
