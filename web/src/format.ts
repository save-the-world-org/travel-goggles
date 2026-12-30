// Every figure comes from the API; an unknown one shows "—".
export const UNKNOWN = '—'

const whole = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 })

const known = (v: number | null | undefined): v is number => typeof v === 'number' && Number.isFinite(v)

export function distance(feet: number | null | undefined, metres: number | null | undefined): string {
  if (!known(feet) || !known(metres)) return UNKNOWN
  return `${whole.format(feet)} ft (${whole.format(metres)} m)`
}

export function feet(ft: number | null | undefined): string {
  return known(ft) ? `${whole.format(ft)} ft` : UNKNOWN
}

export function minutes(m: number | null | undefined): string {
  return known(m) ? `about ${m} min` : UNKNOWN
}

// clock is a time on the glasses' 24-hour local clock, such as 13:30.
export function clock(d: Date): string {
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

// countdown is the time left, such as "in 1 h 5 min"; past is said once it has gone.
export function countdown(left: number | null, past: string): string {
  if (left === null) return past
  const h = Math.floor(left / 60)
  const m = left % 60
  if (h === 0) return `in ${m} min`
  return m === 0 ? `in ${h} h` : `in ${h} h ${m} min`
}
