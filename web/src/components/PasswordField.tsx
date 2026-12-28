import { useId, useState, type InputHTMLAttributes, type ReactNode } from 'react'

interface Props extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> {
  label: string
  error?: string
  hint?: ReactNode
}

/** A password box with a Show button, so people can check what they typed. The password starts hidden every time the page opens. */
export function PasswordField({ label, error, hint, ...input }: Props) {
  const id = useId()
  const [shown, setShown] = useState(false)
  const describedBy = [error && `${id}-err`, hint && `${id}-hint`].filter(Boolean).join(' ') || undefined
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <div className="password-box">
        <input id={id} aria-invalid={error ? true : undefined} aria-describedby={describedBy} autoCapitalize="off" spellCheck={false} {...input} type={shown ? 'text' : 'password'} />
        <button type="button" aria-label={shown ? 'Hide password' : 'Show password'} aria-controls={id} onClick={() => setShown(!shown)}>{shown ? 'Hide' : 'Show'}</button>
      </div>
      {hint && <small id={`${id}-hint`} className="hint">{hint}</small>}
      {error && <small id={`${id}-err`} className="error">{error}</small>}
    </div>
  )
}
