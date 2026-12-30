import { useEffect, useState } from 'react'

// The traveler's trip: kept only in the glasses' own storage, never sent to the server (AGENTS.md, Rules).
// Any field may be empty; the gate, seat and group are left out when there are none.
export type Trip = { departure: string; code: string; flight: string; gate?: string; seat?: string; group?: string }

const KEY = 'travelGoggles.trip'

// When the host blocks storage, the trip lasts for the session only.
let memory: Trip | null = null

export function loadTrip(): Trip | null {
  try {
    const raw = localStorage.getItem(KEY)
    if (raw === null) return memory
    const t = JSON.parse(raw) as Partial<Trip> | null
    return {
      departure: typeof t?.departure === 'string' ? t.departure : '',
      code: typeof t?.code === 'string' ? t.code : '',
      // Trips saved before the flight field load without one.
      flight: typeof t?.flight === 'string' ? t.flight : '',
      // Trips saved before the gate field load without one.
      ...(typeof t?.gate === 'string' && t.gate ? { gate: t.gate } : {}),
      // Trips saved before the seat and group fields load without them.
      ...(typeof t?.seat === 'string' && t.seat ? { seat: t.seat } : {}),
      ...(typeof t?.group === 'string' && t.group ? { group: t.group } : {}),
    }
  } catch {
    return memory
  }
}

export function saveTrip(t: Trip) {
  memory = t
  try {
    localStorage.setItem(KEY, JSON.stringify(t))
  } catch {
    // Blocked storage: memory holds it.
  }
}

export function clearTrip() {
  memory = null
  try {
    localStorage.removeItem(KEY)
  } catch {
    // Blocked storage: nothing was kept there.
  }
}

// parseCode answers the confirmation code in upper case, or null unless it is six letters or digits.
export function parseCode(typed: string): string | null {
  const c = typed.trim().toUpperCase()
  return /^[A-Z0-9]{6}$/.test(c) ? c : null
}

// parseFlight answers the flight in upper case with single spaces, such as "UA 924", or null unless it is up to 8
// letters, digits and spaces.
export function parseFlight(typed: string): string | null {
  const f = typed.trim().replace(/\s+/g, ' ').toUpperCase()
  return /^[A-Z0-9][A-Z0-9 ]{0,7}$/.test(f) ? f : null
}

// parseGate answers the gate in upper case, such as "B41", or null unless it is up to 4 letters or digits.
export function parseGate(typed: string): string | null {
  const g = typed.trim().toUpperCase()
  return /^[A-Z0-9]{1,4}$/.test(g) ? g : null
}

// parseSeat answers the seat in upper case, such as "23A", or null unless it is 1 to 3 digits and a letter.
export function parseSeat(typed: string): string | null {
  const s = typed.trim().toUpperCase()
  return /^[0-9]{1,3}[A-Z]$/.test(s) ? s : null
}

// parseGroup answers the boarding group in upper case with single spaces, such as "3" or "ZONE 2", or null unless it
// is up to 8 letters, digits and spaces.
export function parseGroup(typed: string): string | null {
  const g = typed.trim().replace(/\s+/g, ' ').toUpperCase()
  return /^[A-Z0-9][A-Z0-9 ]{0,7}$/.test(g) ? g : null
}

// parseDeparture answers "HH:MM" for a time typed as 14:30, 1430 or 9:05, or null.
export function parseDeparture(typed: string): string | null {
  const m = /^(\d{1,2}):?(\d{2})$/.exec(typed.trim())
  if (!m) return null
  const h = Number(m[1])
  const min = Number(m[2])
  if (h > 23 || min > 59) return null
  return `${String(h).padStart(2, '0')}:${m[2]}`
}

const MINUTE = 60_000

// departureAt is the departure in the glasses' local clock: today, or tomorrow when that time has passed today.
export function departureAt(now: Date, hhmm: string): Date {
  const [h, m] = hhmm.split(':').map(Number)
  const d = new Date(now)
  d.setHours(h, m, 0, 0)
  if (d.getTime() < now.getTime()) d.setDate(d.getDate() + 1)
  return d
}

export const checkInCloses = (departure: Date) => new Date(departure.getTime() - 60 * MINUTE)
export const boardingStarts = (departure: Date) => new Date(departure.getTime() - 40 * MINUTE)

// timeLeft is the whole minutes from now until t, rounded up, or null once t has passed.
export function timeLeft(now: Date, t: Date): number | null {
  const ms = t.getTime() - now.getTime()
  return ms > 0 ? Math.ceil(ms / MINUTE) : null
}

export const arrival = (now: Date, routeMinutes: number) => new Date(now.getTime() + routeMinutes * MINUTE)

// boardingVerdict says whether a walk of routeMinutes, starting now, ends at the gate before boarding starts.
// An unknown route time answers null, which the screen shows as "—".
export function boardingVerdict(now: Date, departure: string, routeMinutes: number | null | undefined): string | null {
  if (typeof routeMinutes !== 'number' || !Number.isFinite(routeMinutes)) return null
  const boarding = boardingStarts(departureAt(now, departure))
  if (boarding.getTime() <= now.getTime()) return 'Boarding has started'
  const spare = Math.floor((boarding.getTime() - arrival(now, routeMinutes).getTime()) / MINUTE)
  if (spare < 0) return 'Boarding starts before you arrive'
  return `You reach the gate about ${spare} min before boarding`
}

// useNow answers the time, updated at the start of each minute, so the countdowns move on their own.
export function useNow(): Date {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    const tick = () => {
      setNow(new Date())
      timer = setTimeout(tick, MINUTE - (Date.now() % MINUTE))
    }
    timer = setTimeout(tick, MINUTE - (Date.now() % MINUTE))
    return () => clearTimeout(timer)
  }, [])
  return now
}
