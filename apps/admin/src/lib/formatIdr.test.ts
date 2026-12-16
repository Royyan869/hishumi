import { describe, expect, it } from 'vitest'
import { formatIdr } from './utils'

// Exact whole-Rupiah formatting: system ledger balances reach Rp 9 quadrillion,
// so grouping must be done on the integer value (BigInt), never via float maths.
describe('formatIdr (exact integer Rupiah)', () => {
  it('groups thousands with dots', () => {
    expect(formatIdr(0)).toBe('Rp 0')
    expect(formatIdr(70_000)).toBe('Rp 70.000')
    expect(formatIdr(870_600)).toBe('Rp 870.600')
  })

  it('formats the 9-quadrillion synthetic reserve floats exactly (no rounding)', () => {
    expect(formatIdr(9_000_000_000_000_000)).toBe('Rp 9.000.000.000.000.000')
    expect(formatIdr(8_999_999_993_680_000)).toBe('Rp 8.999.999.993.680.000')
  })

  it('renders negative revenue buckets with a leading minus', () => {
    expect(formatIdr(-8_000)).toBe('Rp -8.000')
    expect(formatIdr(-1_234_567)).toBe('Rp -1.234.567')
  })

  it('truncates fractional input (money is whole Rupiah)', () => {
    expect(formatIdr(1_234.9)).toBe('Rp 1.234')
  })

  it('does not throw on a non-finite value', () => {
    expect(formatIdr(Number.NaN)).toBe('Rp —')
  })
})
