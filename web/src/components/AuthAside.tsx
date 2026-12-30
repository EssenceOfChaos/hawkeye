import type { ComponentType, ReactNode, SVGProps } from 'react'
import { ArrowRightStartOnRectangleIcon, BellAlertIcon, CalendarDaysIcon, ClockIcon, CommandLineIcon, CreditCardIcon, DevicePhoneMobileIcon, EnvelopeIcon, GlobeAltIcon, KeyIcon, NoSymbolIcon, RectangleStackIcon, UserGroupIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import type { Usage } from '../api'
import { useApi } from '../hooks'
import { formatPeriod } from '../format'
import plans from '../plans.json'
import { Scout, type ScoutPose } from './Scout'

interface Point { icon: ComponentType<SVGProps<SVGSVGElement>>; title: string; text: ReactNode }

/** The panel beside the sign-up form and the other account pages; on a narrow screen it goes below, so the form always comes first. */
function Aside({ title, pose, points }: { title: string; pose: ScoutPose; points: Point[] }) {
  return (
    <aside className="auth-aside" aria-labelledby="auth-aside-title">
      <Scout pose={pose} size={132} className="auth-scout" />
      <h2 id="auth-aside-title">{title}</h2>
      <ul>
        {points.map(({ icon: Icon, title, text }) => (
          <li key={title}>
            <Icon aria-hidden="true" />
            <div>
              <strong>{title}</strong>
              <p>{text}</p>
            </div>
          </li>
        ))}
      </ul>
    </aside>
  )
}

/** What the plan someone is signing up for includes, from plans.json. A plan name it doesn't know shows nothing rather than the wrong list. */
export function SignUpAside({ planName = 'Free' }: { planName?: string }) {
  const plan = plans.find((p) => p.name === planName)
  if (!plan) return null
  const free = plan.monthly_price_cents === 0
  return (
    <Aside title={`What you get on ${plan.name}`} pose="wave" points={[
      { icon: GlobeAltIcon, title: `${plan.max_monitors} monitors`, text: `Websites, APIs, cron jobs and DNS records, checked every ${formatPeriod(plan.minimum_check_interval_seconds)}.` },
      { icon: BellAlertIcon, title: 'Alerts where you work', text: 'Email, Slack, Teams, Discord, Telegram, PagerDuty and more.' },
      { icon: CalendarDaysIcon, title: 'Warnings before things expire', text: `SSL certificates, and up to ${plan.max_domains} domains.` },
      { icon: RectangleStackIcon, title: `${plan.max_status_pages} public status page${plan.max_status_pages === 1 ? '' : 's'}`, text: 'Show your users what’s up and post updates.' },
      free
        ? { icon: ClockIcon, title: 'No end date', text: 'It isn’t a trial. Upgrade only when you need more.' }
        : { icon: UserGroupIcon, title: `${plan.max_team_members} team members`, text: 'Everyone sees the same monitors and incidents.' },
    ]} />
  )
}

export function ForgotPasswordAside() {
  return (
    <Aside title="What happens next" pose="stand" points={[
      { icon: EnvelopeIcon, title: 'We email you a link', text: 'Its subject is “Reset your HawkEye password”.' },
      { icon: ClockIcon, title: 'It works for 1 hour', text: 'Each link works once. If you ask for another, only the newest works.' },
      { icon: KeyIcon, title: 'You choose a new password', text: 'This also works if you signed up with a “Continue with” button and never set one.' },
    ]} />
  )
}

/** What saving a new password does (ResetPassword in internal/auth/service.go), said before people press the button. */
export function ResetPasswordAside({ keepAccess }: { keepAccess: boolean }) {
  return (
    <Aside title="When you save it" pose="check" points={[
      { icon: ArrowRightStartOnRectangleIcon, title: 'You’re signed out everywhere', text: 'Sign in again with the new password on each device.' },
      keepAccess
        ? { icon: CommandLineIcon, title: 'Your API keys and connected apps keep working', text: 'After you sign in, check on the API keys page that you know them all.' }
        : { icon: CommandLineIcon, title: 'Your API keys and connected apps stop working', text: 'In case someone else added them. Create new keys for your scripts, and connect apps such as Claude again.' },
      { icon: DevicePhoneMobileIcon, title: 'Two-factor sign-in stays on', text: 'If you use it, you still need your code or a recovery code.' },
    ]} />
  )
}

/** What accepting an invitation does (Accept in internal/invitations/invitations.go). */
export function InviteAside() {
  return (
    <Aside title="When you join" pose="wave" points={[
      { icon: GlobeAltIcon, title: 'You see what the team sees', text: 'Their websites, incidents and uptime. You can add and change monitors too.' },
      { icon: CreditCardIcon, title: 'You don’t pay anything', text: 'The team’s owner looks after the plan and billing.' },
      { icon: UserGroupIcon, title: 'Your own account stays separate', text: 'Switch between the two at the top of any page. The team can’t see your own monitors.' },
      { icon: EnvelopeIcon, title: 'The owner is told', text: 'They get an email saying that you joined.' },
    ]} />
  )
}

/** After verifying an address. Someone who came through the home page already has monitors: they hear that alerts work now, not to add one. */
export function VerifiedAside() {
  const usage = useApi<{ usage: Usage }>('/usage')
  const monitors = usage.data?.usage.monitors_used ?? 0
  if (usage.loading) return null
  return (
    <Aside title="What you can do now" pose="check" points={[
      monitors > 0
        ? { icon: GlobeAltIcon, title: 'Your alerts are on', text: <>If one of your <Link to="/monitors">{monitors === 1 ? 'monitors' : `${monitors} monitors`}</Link> goes down, we email you at this address.</> }
        : { icon: GlobeAltIcon, title: 'Watch a website', text: <><Link to="/monitors">Add a monitor</Link>. If the site goes down, we email you at this address.</> },
      { icon: BellAlertIcon, title: 'Choose where alerts go', text: <>Add Slack, Teams, Discord and more on the <Link to="/notifications">Alerts page</Link>.</> },
      { icon: UserGroupIcon, title: 'Joining a team?', text: 'Go back to your invitation, or open the link in that email again, and accept it.' },
    ]} />
  )
}

/** For someone another person added; they may have no account, and only the owner can take the address off again. */
export function ConfirmAlertAside() {
  return (
    <Aside title="Before you agree" pose="stand" points={[
      { icon: BellAlertIcon, title: 'What you’ll get', text: 'An email when one of their websites goes down and when it’s back, and warnings before things such as certificates expire.' },
      { icon: UserGroupIcon, title: 'No account needed', text: 'It’s free, and you don’t have to sign up for anything.' },
      { icon: NoSymbolIcon, title: 'Changed your mind later?', text: 'Ask the person who added you to remove your address.' },
    ]} />
  )
}

export function UnsubscribeAside() {
  return (
    <Aside title="What you’ll still get" pose="stand" points={[
      { icon: BellAlertIcon, title: 'Alerts about your monitors', text: 'Change where those go on the Alerts page.' },
      { icon: KeyIcon, title: 'Account and security emails', text: 'Such as password resets and receipts.' },
    ]} />
  )
}

export function WaitlistAside() {
  return (
    <Aside title="What you’re agreeing to" pose="stand" points={[
      { icon: EnvelopeIcon, title: 'One email', text: 'We send it when the feature is ready, then delete your address from the list.' },
      { icon: NoSymbolIcon, title: 'Nothing else', text: 'We don’t use your address for newsletters or anything other than this.' },
      { icon: ArrowRightStartOnRectangleIcon, title: 'Changed your mind later?', text: 'The email you came from has a link that takes you off the list.' },
    ]} />
  )
}
