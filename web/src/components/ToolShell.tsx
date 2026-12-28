import { Link } from 'react-router'
import { trackEvent } from '../analytics'
import { useSignedIn } from '../auth'
import { PageFooter } from './PageFooter'
import { SiteHeader } from './SiteHeader'
import { ToolCta } from './ToolCta'

/**
 * The frame around a free tool: public header and footer, the page heading, and the call to action to sign up. `tool` names the tool in
 * analytics (tool_cta_click). The call to action says only what HawkEye does today. A tool with a different next step passes `offer` in its place.
 * A tool with `form` and `result` gets a wide page: the two stand side by side at the top, so the answer appears where the visitor is already looking.
 */
export function ToolShell({ tool, title, intro, form, result, cta, offer, children }: {
  tool: string
  title: string
  intro: string
  form?: React.ReactNode
  result?: React.ReactNode
  children: React.ReactNode
} & ({ cta: { heading: string; text: string }; offer?: undefined } | { cta?: undefined; offer: React.ReactNode })) {
  const signedIn = useSignedIn()
  const heading = (
    <>
      <p className="tool-back"><Link to="/tools">All free tools</Link></p>
      <h1>{title}</h1>
      <p className="tool-intro">{intro}</p>
    </>
  )
  return (
    <>
      <SiteHeader />
      <div className={form ? 'legal tool tool-wide' : 'legal tool'}>
        <main>
          {form ? (
            <div className="tool-hero">
              <div>
                {heading}
                {form}
              </div>
              <div className="tool-hero-result">{result}</div>
            </div>
          ) : heading}
          {children}
          {cta ? (
            <ToolCta heading={cta.heading}>
              <p>{cta.text}</p>
              <p>
                <Link className="button primary" to={signedIn ? '/dashboard' : '/register'} onClick={() => trackEvent('tool_cta_click', { tool })}>
                  {signedIn ? 'Open dashboard' : 'Create free account'}
                </Link>
              </p>
            </ToolCta>
          ) : offer}
        </main>
      </div>
      <PageFooter home />
    </>
  )
}
