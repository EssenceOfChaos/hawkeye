import { useState } from 'react'
import { api, ApiError, type DnsReport } from '../api'
import { trackEvent } from '../analytics'
import { siteHost } from './securityReport'
import { useHostParam } from './useHostParam'
import { useToolUse } from './useToolTracking'

/** Why a lookup failed. The code is empty when the server couldn't be reached. */
export type LookupError = { code: string; message: string }

/** One lookup of a name's DNS records (POST /tools/dns-lookup). Throws a LookupError. */
export async function requestDns(host: string): Promise<DnsReport> {
  try {
    return await api<DnsReport>('POST', '/tools/dns-lookup', { host })
  } catch (err) {
    const failed: LookupError = err instanceof ApiError
      ? { code: err.code, message: err.message }
      : { code: '', message: 'We could not reach the lookup. Check your connection and try again.' }
    throw failed
  }
}

/** The answer for one record type. */
export const section = (r: DnsReport, type: string) => r.sections.find((s) => s.type === type)

/**
 * The state of a free tool that looks up DNS records: DNS Lookup, CNAME Lookup and TXT Record Lookup. `isFound` says whether a report holds what the
 * tool is for; analytics gets that and the tool's name, never the name looked up.
 */
export function useDnsLookup(tool: string, isFound: (r: DnsReport) => boolean) {
  const used = useToolUse(tool)
  const [host, setHost] = useState(useHostParam())
  const [asked, setAsked] = useState('')
  const [busy, setBusy] = useState(false)
  const [report, setReport] = useState<DnsReport | null>(null)
  const [error, setError] = useState<LookupError | null>(null)

  /** Looks up a name and leaves it in the field. `notFound` replaces the usual message when the name doesn't exist. */
  async function lookUp(name: string, notFound?: string) {
    if (busy) return
    used()
    setHost(name)
    setAsked(siteHost(name))
    setBusy(true)
    setError(null)
    try {
      const r = await requestDns(name)
      setReport(r)
      trackEvent('tool_result', { tool, status: isFound(r) ? 'found' : 'empty' })
    } catch (err) {
      setReport(null)
      const failed = err as LookupError
      setError(notFound && failed.code === 'HOST_NOT_FOUND' ? { ...failed, message: notFound } : failed)
    } finally {
      setBusy(false)
    }
  }

  return { host, setHost, /** The name being looked up. */ asked, busy, report, error, lookUp }
}
