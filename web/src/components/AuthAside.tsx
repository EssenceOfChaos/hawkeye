import type { ComponentType, ReactNode, SVGProps } from 'react'
import { ArrowRightStartOnRectangleIcon, BellAlertIcon, CalendarDaysIcon, ChatBubbleLeftRightIcon, ClockIcon, CommandLineIcon, DevicePhoneMobileIcon, EnvelopeIcon, GlobeAltIcon, KeyIcon, RectangleStackIcon, SignalIcon, UserGroupIcon } from '@heroicons/react/24/outline'
import { Link } from 'react-router'
import { STATUS_URL } from '../brand'
import { formatPeriod } from '../format'
import plans from '../plans.json'
import { Scout, type ScoutPose } from './Scout'

interface Point { icon: ComponentType<SVGProps<SVGSVGElement>>; title: string; text: ReactNode }

/** The panel beside the sign-in and sign-up forms; on a narrow screen it goes below, so the form always comes first. */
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

export function SignInAside() {
  return (
    <Aside title="Trouble signing in?" pose="stand" points={[
      { icon: KeyIcon, title: 'Never set a password?', text: 'Use the same “Continue with” button you signed up with.' },
      { icon: SignalIcon, title: 'Is it us?', text: <>See whether HawkEye is up on <a href={STATUS_URL}>HawkEye status</a>.</> },
      { icon: ChatBubbleLeftRightIcon, title: 'Still stuck?', text: <><Link to="/contact">Contact us</Link> and we’ll take a look.</> },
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
