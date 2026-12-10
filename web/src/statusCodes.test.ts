import { describe, expect, it } from 'vitest'
import { parseStatusCodes, statusCodesInput, statusCodesText, statusCodesWords } from './statusCodes'

describe('status codes', () => {
  it('reads codes and classes however they are separated', () => {
    expect(parseStatusCodes('200, 401')).toEqual(['200', '401'])
    expect(parseStatusCodes(' 2XX 404;418 ')).toEqual(['2xx', '404', '418'])
    expect(parseStatusCodes('200 or 204')).toEqual(['200', '204'])
    expect(statusCodesInput('  ')).toBeNull()
  })

  it('shows the list, or the single code from an older response', () => {
    expect(statusCodesText({ expected_status_codes: ['2xx', '401'], expected_status_code: null })).toBe('2xx, 401')
    expect(statusCodesText({ expected_status_code: 204 })).toBe('204')
    expect(statusCodesText({ expected_status_codes: null, expected_status_code: null })).toBe('')
  })

  it('words the list as alerts do', () => {
    expect(statusCodesWords(['200'])).toBe('200')
    expect(statusCodesWords(['200', '401'])).toBe('200 or 401')
    expect(statusCodesWords(['2xx', '401', '403'])).toBe('2xx, 401 or 403')
  })
})
