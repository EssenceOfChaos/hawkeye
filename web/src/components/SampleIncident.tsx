/** What HawkEye tells you about an outage, as an example: in the hero of the home page and of /monitoring. */
export function SampleIncident() {
  return (
    <figure className="home-incident">
      <div className="home-card">
        <p className="home-incident-title"><span className="home-incident-dot" aria-hidden="true" />Checkout API is offline</p>
        <ol>
          <li><span className="incident-time">2:14:00</span> <span>A deploy finishes</span></li>
          <li>
            <span className="incident-time">2:20:00</span>{' '}
            <span><strong>Check fails</strong> <span className="incident-detail">502 Bad Gateway from 3 of 3 locations</span></span>
          </li>
          <li>
            <span className="incident-time">2:20:15</span>{' '}
            <span>
              <strong className="confirmed">Fails again, so the outage is confirmed</strong> <span className="incident-detail">Alert sent by email and Slack</span>
            </span>
          </li>
        </ol>
        <dl>
          <dt>Likely cause</dt>
          <dd>The deploy left the application failing behind the CDN.</dd>
          <dt>First thing to check</dt>
          <dd>That deploy’s logs, or roll it back.</dd>
        </dl>
      </div>
      <figcaption>Sample incident. The cause is optional AI analysis, which may be wrong.</figcaption>
    </figure>
  )
}
