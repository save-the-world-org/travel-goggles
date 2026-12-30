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
  parseGate,
  parseGroup,
  parseSeat,
  saveTrip,
  timeLeft,
  useNow,
  type Trip,
} from './trip'

// TripCard keeps the departure time, confirmation code and flight on the glasses and counts down to check-in closing and
// boarding. Nothing here calls the API. onWaiting, behind WAITING_VIEW, adds the Gate field and a Waiting button.
// seats, behind BOARDING_VIEW, adds the Seat and Group fields on one row.
export function TripCard({ onWaiting, seats = false }: { onWaiting?: () => void; seats?: boolean }) {
  const now = useNow()
  const [trip, setTrip] = useState<Trip | null>(loadTrip)
  const [departure, setDeparture] = useState(trip?.departure ?? '')
  const [code, setCode] = useState(trip?.code ?? '')
  const [flight, setFlight] = useState(trip?.flight ?? '')
  const [gate, setGate] = useState(trip?.gate ?? '')
  const [seat, setSeat] = useState(trip?.seat ?? '')
  const [group, setGroup] = useState(trip?.group ?? '')
  const [problem, setProblem] = useState<string | null>(null)
  const first = useFocusOnMount<HTMLInputElement>()

  const save = (e: FormEvent) => {
    e.preventDefault()
    const d = departure.trim() ? parseDeparture(departure) : ''
    const c = code.trim() ? parseCode(code) : ''
    const f = flight.trim() ? parseFlight(flight) : ''
    const g = gate.trim() ? parseGate(gate) : ''
    if (d === null) return setProblem('Type the departure time as HH:MM, such as 14:30.')
    if (c === null) return setProblem('The confirmation code is 6 letters or digits.')
    if (f === null) return setProblem('The flight is up to 8 letters, digits and spaces, such as UA 924.')
    if (g === null) return setProblem('The gate is up to 4 letters or digits, such as B41.')
    const s = seat.trim() ? parseSeat(seat) : ''
    const gr = group.trim() ? parseGroup(group) : ''
    if (s === null) return setProblem('The seat is a row of up to 3 digits and a letter, such as 23A.')
    if (gr === null) return setProblem('The group is up to 8 letters, digits and spaces, such as 3 or Zone 2.')
    const next: Trip = {
      departure: d,
      code: c,
      flight: f,
      ...(g ? { gate: g } : {}),
      ...(s ? { seat: s } : {}),
      ...(gr ? { group: gr } : {}),
    }
    saveTrip(next)
    setTrip(next)
    setDeparture(d)
    setCode(c)
    setFlight(f)
    setGate(g)
    setSeat(s)
    setGroup(gr)
    setProblem(null)
  }

  const clear = () => {
    clearTrip()
    setTrip(null)
    setDeparture('')
    setCode('')
    setFlight('')
    setGate('')
    setSeat('')
    setGroup('')
    setProblem(null)
  }

  const saveButton = (
    <button type="submit" className="choice w-auto">
      Save
    </button>
  )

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
          {!onWaiting && !seats && saveButton}
        </label>
        {onWaiting && (
          <label className="flex items-center gap-3">
            <span className="w-32">Gate</span>
            <input
              className="field w-40"
              value={gate}
              onInput={(e) => setGate((e.target as HTMLInputElement).value)}
              placeholder="B41"
              autoCapitalize="characters"
              autoComplete="off"
            />
            {!seats && saveButton}
          </label>
        )}
        {seats && (
          <div className="flex items-center gap-3">
            <label className="flex items-center gap-3">
              <span className="w-32">Seat</span>
              <input
                className="field w-20"
                value={seat}
                onInput={(e) => setSeat((e.target as HTMLInputElement).value)}
                placeholder="23A"
                autoCapitalize="characters"
                autoComplete="off"
              />
            </label>
            <label className="flex items-center gap-3">
              <span>Group</span>
              <input
                className="field w-32"
                value={group}
                onInput={(e) => setGroup((e.target as HTMLInputElement).value)}
                placeholder="3"
                autoCapitalize="characters"
                autoComplete="off"
              />
            </label>
            {saveButton}
          </div>
        )}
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
        {onWaiting && (
          <button type="button" className="choice" onClick={onWaiting}>
            Waiting
          </button>
        )}
        <button type="button" className="choice" onClick={() => history.back()}>
          Back
        </button>
      </div>
      <p className="text-dim text-xs">Kept only on these glasses, never sent anywhere.</p>
    </Screen>
  )
}
