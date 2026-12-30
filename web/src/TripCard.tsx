import { useState, type FormEvent } from 'react'
import { Screen } from './Screen'
import { useFocusOnMount } from './focus'
import { clock, countdown } from './format'
import {
  boardingStarts,
  checkInCloses,
  clearTrip,
  departureAt,
  loadTrip,
  parseCode,
  parseDeparture,
  parseFlight,
  saveTrip,
  timeLeft,
  useNow,
  type Trip,
} from './trip'

// TripCard keeps the departure time, confirmation code and flight on the glasses and counts down to check-in closing and
// boarding. Nothing here calls the API.
export function TripCard() {
  const now = useNow()
  const [trip, setTrip] = useState<Trip | null>(loadTrip)
  const [departure, setDeparture] = useState(trip?.departure ?? '')
  const [code, setCode] = useState(trip?.code ?? '')
  const [flight, setFlight] = useState(trip?.flight ?? '')
  const [problem, setProblem] = useState<string | null>(null)
  const first = useFocusOnMount<HTMLInputElement>()

  const save = (e: FormEvent) => {
    e.preventDefault()
    const d = departure.trim() ? parseDeparture(departure) : ''
    const c = code.trim() ? parseCode(code) : ''
    const f = flight.trim() ? parseFlight(flight) : ''
    if (d === null) return setProblem('Type the departure time as HH:MM, such as 14:30.')
    if (c === null) return setProblem('The confirmation code is 6 letters or digits.')
    if (f === null) return setProblem('The flight is up to 8 letters, digits and spaces, such as UA 924.')
    const next = { departure: d, code: c, flight: f }
    saveTrip(next)
    setTrip(next)
    setDeparture(d)
    setCode(c)
    setFlight(f)
    setProblem(null)
  }

  const clear = () => {
    clearTrip()
    setTrip(null)
    setDeparture('')
    setCode('')
    setFlight('')
    setProblem(null)
  }

  const dep = trip?.departure ? departureAt(now, trip.departure) : null

  return (
    <Screen title="Your trip">
      <form onSubmit={save} className="flex flex-col gap-2">
        <label className="flex items-center gap-3">
          <span className="w-32">Departs</span>
          <input
            className="field"
            value={departure}
            onInput={(e) => setDeparture((e.target as HTMLInputElement).value)}
            placeholder="14:30"
            inputMode="numeric"
            autoComplete="off"
            ref={first}
          />
        </label>
        <label className="flex items-center gap-3">
          <span className="w-32">Flight</span>
          <input
            className="field w-40"
            value={flight}
            onInput={(e) => setFlight((e.target as HTMLInputElement).value)}
            placeholder="UA 924"
            autoCapitalize="characters"
            autoComplete="off"
          />
        </label>
        <label className="flex items-center gap-3">
          <span className="w-32">Code</span>
          <input
            className="field w-40"
            value={code}
            onInput={(e) => setCode((e.target as HTMLInputElement).value)}
            placeholder="AB12CD"
            autoCapitalize="characters"
            autoComplete="off"
          />
          <button type="submit" className="choice w-auto">
            Save
          </button>
        </label>
        {problem && <p role="alert">{problem}</p>}
      </form>
      {dep && (
        <div className="flex flex-col text-lg">
          <p>
            Check-in closes {clock(checkInCloses(dep))}{' '}
            <span className="text-dim">{countdown(timeLeft(now, checkInCloses(dep)), 'closed')}</span>
          </p>
          <p>
            Boarding starts {clock(boardingStarts(dep))}{' '}
            <span className="text-dim">{countdown(timeLeft(now, boardingStarts(dep)), 'started')}</span>
          </p>
        </div>
      )}
      {trip?.code && (
        <p aria-label="Confirmation code" className="font-mono text-5xl font-bold tracking-widest">
          {trip.code}
        </p>
      )}
      <div className="mt-auto flex gap-2">
        <button type="button" className="choice" onClick={clear}>
          Clear trip
        </button>
        <button type="button" className="choice" onClick={() => history.back()}>
          Back
        </button>
      </div>
      <p className="text-dim text-xs">Kept only on these glasses, never sent anywhere.</p>
    </Screen>
  )
}
