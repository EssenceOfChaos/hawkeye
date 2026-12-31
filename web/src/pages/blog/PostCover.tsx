import { ArrowUturnDownIcon, CheckIcon, ClockIcon, XMarkIcon } from '@heroicons/react/24/outline'
import type { ReactNode } from 'react'

const COVERS: Record<string, ReactNode> = {
  '/blog/post-quantum-cryptography': (
    <span className="cover-log">
      <span><i>AES</i> still fine <CheckIcon /></span>
      <span><i>your site</i> test it <ClockIcon /></span>
      <span className="cover-missing"><i>the hype</i> skip it <XMarkIcon /></span>
    </span>
  ),
  '/blog/what-is-mttr': (
    <span className="cover-cron cover-sum">
      {[['120', 'minutes'], ['÷'], ['4', 'outages'], ['='], ['30', 'MTTR']].map(([value, name = '']) => <span key={value}><b>{value}</b>{name}</span>)}
    </span>
  ),
  '/blog/error-522': (
    <span className="cover-log">
      <span><i>1</i> browser <CheckIcon /></span>
      <span><i>2</i> Cloudflare <CheckIcon /></span>
      <span className="cover-missing"><i>3</i> no reply… <ClockIcon /></span>
    </span>
  ),
  '/blog/err-too-many-redirects': (
    <span className="cover-log">
      <span><i>301</i> www.example.com <ArrowUturnDownIcon /></span>
      <span><i>301</i> example.com <ArrowUturnDownIcon /></span>
      <span className="cover-missing"><i>301</i> www.example.com <XMarkIcon /></span>
    </span>
  ),
  '/blog/crontab-every-5-minutes': (
    <span className="cover-cron">
      {[['*/5', 'minute'], ['*', 'hour'], ['*', 'day'], ['*', 'month'], ['*', 'weekday']].map(([value, name]) => <span key={name}><b>{value}</b>{name}</span>)}
    </span>
  ),
  '/blog/error-520': (
    <span className="cover-log">
      <span><i>1</i> browser <CheckIcon /></span>
      <span><i>2</i> Cloudflare <CheckIcon /></span>
      <span className="cover-missing"><i>3</i> server <XMarkIcon /></span>
    </span>
  ),
  '/blog/err-cert-date-invalid': (
    <span className="cover-log">
      <span><i>valid from</i> Sep 28 <CheckIcon /></span>
      <span><i>valid until</i> Dec 27 <CheckIcon /></span>
      <span className="cover-missing"><i>today</i> Dec 28 <XMarkIcon /></span>
    </span>
  ),
  '/blog/cron-job-not-running': (
    <span className="cover-log">
      <span><i>01:00</i> cleanup.sh <CheckIcon /></span>
      <span className="cover-missing"><i>02:00</i> backup.sh <XMarkIcon /></span>
      <span><i>03:00</i> report.sh <CheckIcon /></span>
    </span>
  ),
  '/blog/what-is-a-cron-expression': (
    <span className="cover-cron">
      {[['30', 'minute'], ['8', 'hour'], ['*', 'day'], ['*', 'month'], ['1-5', 'weekday']].map(([value, name]) => <span key={name}><b>{value}</b>{name}</span>)}
    </span>
  ),
  '/blog/the-backup-warning-nobody-saw': (
    <span className="cover-nights">
      {['M', 'T', 'W', 'T', 'F', 'S', 'S'].map((day, i) => <span key={i} className={i === 5 ? 'cover-missing' : undefined}>{i === 5 ? <XMarkIcon /> : <CheckIcon />}{day}</span>)}
    </span>
  ),
}

/** A post's picture on the blog's list: a small drawing of its subject. The title beside it says the same, so screen readers skip it. */
export function PostCover({ path }: { path: string }) {
  return <div className="post-cover" aria-hidden="true">{COVERS[path]}</div>
}
