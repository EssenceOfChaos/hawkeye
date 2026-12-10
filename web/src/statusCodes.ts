/** Accepted response statuses: exact codes ("401") and classes ("2xx"). Empty means any status below 400. */

/** The statuses typed in a field: "200, 401" or "2xx 404" or "200 or 204". The server checks and normalizes them. */
export function parseStatusCodes(text: string): string[] {
  return text
    .split(/[\s,;]+|\bor\b/i)
    .map((s) => s.trim().toLowerCase())
    .filter((s) => s !== '')
}

/** A monitor's or step's accepted statuses as typed in a field, from the list or, for a response from an older server, the single code. */
export function statusCodesText(x: { expected_status_codes?: string[] | null; expected_status_code?: number | null }): string {
  if (x.expected_status_codes && x.expected_status_codes.length > 0) return x.expected_status_codes.join(', ')
  return x.expected_status_code != null ? String(x.expected_status_code) : ''
}

/** "200", "200 or 401", "2xx, 401 or 403": the statuses as a phrase, matching the server's alert wording. */
export function statusCodesWords(codes: string[]): string {
  if (codes.length <= 1) return codes.join('')
  return `${codes.slice(0, -1).join(', ')} or ${codes[codes.length - 1]}`
}

/** The field's text as the API field: null for none, so any status below 400 counts as up. */
export function statusCodesInput(text: string): string[] | null {
  const codes = parseStatusCodes(text)
  return codes.length > 0 ? codes : null
}
