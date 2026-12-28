// Every figure comes from the API; an unknown one shows "—".
export const UNKNOWN = '—'

const whole = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 })

const known = (v: number | null | undefined): v is number => typeof v === 'number' && Number.isFinite(v)

export function distance(feet: number | null | undefined, metres: number | null | undefined): string {
  if (!known(feet) || !known(metres)) return UNKNOWN
  return `${whole.format(feet)} ft (${whole.format(metres)} m)`
}

export function minutes(m: number | null | undefined): string {
  return known(m) ? `about ${m} min` : UNKNOWN
}
