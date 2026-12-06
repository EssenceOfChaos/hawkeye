import { useId } from 'react'

// Authenticator codes are always 6 digits (internal/twofactor/totp.go). Recovery codes have their own plain field.
const CODE_DIGITS = 6

type Props = {
  label: string
  value: string
  onChange: (code: string) => void
  hint?: string
  autoFocus?: boolean
}

/** onlyDigits keeps the first 6 digits of what was typed or pasted, so "123 456" from an app that groups the code still fits. */
function onlyDigits(raw: string): string {
  return raw.replace(/\D/g, '').slice(0, CODE_DIGITS)
}

/**
 * CodeInput is a 6-digit authenticator code as six boxes (daisyUI's OTP). It is one real input drawn over the boxes, so typing, pasting,
 * autofill from the phone's keyboard and screen readers all work as with a plain field.
 */
export function CodeInput({ label, value, onChange, hint, autoFocus }: Props) {
  const id = useId()
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <label className="d-otp code-input">
        {Array.from({ length: CODE_DIGITS }, (_, i) => <span key={i} aria-hidden="true" />)}
        {/* No maxLength: it would cut a pasted "123 456" before onlyDigits could drop the space. */}
        <input id={id} type="text" inputMode="numeric" autoComplete="one-time-code" pattern={`[0-9]{${CODE_DIGITS}}`} required autoFocus={autoFocus}
          aria-describedby={hint ? `${id}-hint` : undefined} value={value} onChange={(e) => onChange(onlyDigits(e.target.value))} />
      </label>
      {hint && <small id={`${id}-hint`} className="hint">{hint}</small>}
    </div>
  )
}
