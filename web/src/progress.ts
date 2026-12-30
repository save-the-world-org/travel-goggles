import type { components } from './api/schema'

type Turn = components['schemas']['Turn']

// Fix is a position the traveler's phone shared: degrees, and its accuracy in metres.
export type Fix = { lat: number; lon: number; accuracy: number }

// A fix less accurate than MAX_ACCURACY is ignored; a turn within REACHED of the traveler is reached.
export const MAX_ACCURACY = 50
export const REACHED = 15

const FEET_PER_METRE = 3.28084
const EARTH_RADIUS = 6371000

type Point = { lat: number; lon: number }

// metres is the great-circle (haversine) distance between two points.
export function metres(a: Point, b: Point): number {
  const rad = Math.PI / 180
  const dLat = (b.lat - a.lat) * rad
  const dLon = (b.lon - a.lon) * rad
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(a.lat * rad) * Math.cos(b.lat * rad) * Math.sin(dLon / 2) ** 2
  return 2 * EARTH_RADIUS * Math.asin(Math.min(1, Math.sqrt(h)))
}

function placed(t: Turn | undefined): Point | null {
  return t && typeof t.lat === 'number' && typeof t.lon === 'number' ? { lat: t.lat, lon: t.lon } : null
}

// progress answers the turn to show and the live feet to it, from the turn shown and a shared fix. A turn is
// reached within REACHED metres, or once passed: when the traveler is nearer the following turn than the turn
// itself is. It only ever moves forward. Without a usable fix, or turns without a real-world position, feet is null
// and the index stays, so the view shows the route's feet and moves on by Next. arrived is true on the last turn (the
// arrival) within REACHED of it.
export function progress(
  turns: Turn[],
  index: number,
  fix: Fix | null,
): { index: number; feet: number | null; arrived: boolean } {
  if (!fix || !Number.isFinite(fix.lat) || !Number.isFinite(fix.lon) || !(fix.accuracy <= MAX_ACCURACY)) {
    return { index, feet: null, arrived: false }
  }
  let i = index
  for (;;) {
    const cur = placed(turns[i])
    if (!cur) return { index: i, feet: null, arrived: false }
    const d = metres(fix, cur)
    const next = placed(turns[i + 1])
    if (!next || (d > REACHED && metres(fix, next) >= metres(cur, next))) {
      return { index: i, feet: d * FEET_PER_METRE, arrived: i === turns.length - 1 && d <= REACHED }
    }
    i++
  }
}
