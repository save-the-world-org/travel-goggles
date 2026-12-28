import { describe, expect, it } from 'vitest'
import { distance, minutes } from './format'

describe('format', () => {
  it.each([
    [654.2, 199.4, '654 ft (199 m)'],
    [3280.8, 1000, '3,281 ft (1,000 m)'],
    [undefined, 10, '—'],
    [10, Number.NaN, '—'],
  ])('distance(%s, %s) is %s', (ft, m, want) => {
    expect(distance(ft, m)).toBe(want)
  })

  it('shows minutes as about, and an unknown time as —', () => {
    expect(minutes(6)).toBe('about 6 min')
    expect(minutes(null)).toBe('—')
  })
})
