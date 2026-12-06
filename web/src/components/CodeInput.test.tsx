import { useState } from 'react'
import { describe, expect, it } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { CodeInput } from './CodeInput'

function Harness() {
  const [code, setCode] = useState('')
  return <CodeInput label="Code" value={code} onChange={setCode} />
}

describe('CodeInput', () => {
  it('is one labeled numeric field drawn as six boxes', () => {
    const { container } = render(<Harness />)
    const input = screen.getByLabelText('Code')
    expect(input).toHaveAttribute('inputmode', 'numeric')
    expect(input).toHaveAttribute('autocomplete', 'one-time-code')
    expect(input).toHaveAttribute('pattern', '[0-9]{6}')
    expect(input).toBeRequired()
    expect(container.querySelectorAll('.d-otp > span')).toHaveLength(6)
  })

  it('keeps only the first six digits of what is typed or pasted', () => {
    render(<Harness />)
    const input = screen.getByLabelText('Code')
    fireEvent.change(input, { target: { value: '123 456' } })
    expect(input).toHaveValue('123456')
    fireEvent.change(input, { target: { value: 'a1b2c3d4e5f6g7' } })
    expect(input).toHaveValue('123456')
  })
})
