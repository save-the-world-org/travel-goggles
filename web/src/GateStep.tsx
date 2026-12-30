import { useState, type FormEvent } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { HERE, useClient, type Client, type GateNotFound, type Here, type Place } from './api/client'
import { Screen } from './Screen'
import { useFocusOnMount } from './focus'
import { POLL_MS } from './PhoneLocation'

type Lookup = { place: Place } | { unknown: string; suggestions: string[] }

async function lookupGate(client: Client, airport: string, gate: string): Promise<Lookup> {
  const { data, error, response } = await client.GET('/v1/airports/{code}/gates/{gate}', {
    params: { path: { code: airport, gate } },
  })
  if (data) return { place: data }
  if (response.status === 404) {
    return { unknown: gate, suggestions: (error as GateNotFound).suggestions ?? [] }
  }
  throw new Error(error?.detail ?? 'Could not check the gate')
}

// GateForm takes a gate typed with the touchpad or Neural Band and checks it with the API.
function GateForm(props: { airport: string; label: string; onPlace: (p: Place) => void; autoFocus?: boolean }) {
  const { airport, label, onPlace, autoFocus } = props
  const client = useClient()
  const [typed, setTyped] = useState('')
  const input = useFocusOnMount<HTMLInputElement>(!!autoFocus)
  const check = useMutation({
    mutationFn: (gate: string) => lookupGate(client, airport, gate),
    onSuccess: (r) => {
      if ('place' in r) onPlace(r.place)
    },
  })
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (typed.trim()) check.mutate(typed.trim())
  }
  const result = check.data
  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <label className="flex items-center gap-3">
        <span className="w-32">{label}</span>
        <input
          className="field"
          value={typed}
          onInput={(e) => setTyped((e.target as HTMLInputElement).value)}
          placeholder="B41"
          autoCapitalize="characters"
          autoComplete="off"
          ref={input}
        />
        <button type="submit" className="choice w-auto">
          OK
        </button>
      </label>
      {check.isError && <p role="alert">{check.error.message}</p>}
      {result && 'unknown' in result && (
        <div role="alert" className="flex flex-col gap-2">
          <p>
            Gate {result.unknown} isn't known at {airport}.
            {result.suggestions.length > 0 && ' Did you mean:'}
          </p>
          <div className="flex gap-2">
            {result.suggestions.map((s) => (
              <button
                key={s}
                type="button"
                className="choice w-auto"
                onClick={() => {
                  setTyped(s)
                  check.mutate(s)
                }}
              >
                {s}
              </button>
            ))}
          </div>
        </div>
      )}
    </form>
  )
}

// GateStep is one screen: enter the gate, then pick where to start from.
export function GateStep(props: {
  airport: string
  gate: Place | null
  // token is the pairing's while START_FROM_HERE is on and the phone is paired; without it, there is no From where I am.
  token?: string | null
  onGate: (p: Place | null) => void
  onStart: (p: Place) => void
  // onTrip opens the trip card; without it, there is no Trip button.
  onTrip?: () => void
  // onWaiting, behind WAITING_VIEW, opens the waiting view; without it, there is no Waiting button.
  onWaiting?: () => void
}) {
  const { airport, gate, token, onGate, onStart, onTrip, onWaiting } = props
  const waiting = onWaiting && (
    <button type="button" className="underline" onClick={onWaiting}>
      Waiting
    </button>
  )
  const client = useClient()
  // Where the phone is, snapped to a walkway, polled so a stop shows within one poll. Null while it is not sharing,
  // is far from every walkway, or the pairing has lapsed.
  const hereQuery = useQuery({
    queryKey: ['here', airport, token],
    enabled: !!gate && !!token,
    refetchInterval: POLL_MS,
    retry: false,
    queryFn: async (): Promise<Here | null> => {
      const { data } = await client.GET('/v1/airports/{code}/here', {
        params: { path: { code: airport }, header: { 'X-Pairing-Token': token! } },
      })
      return data ?? null
    },
  })
  const here = token && !hereQuery.isError ? (hereQuery.data ?? null) : null
  const detail = useQuery({
    queryKey: ['airport', airport],
    queryFn: async () => {
      const { data, error } = await client.GET('/v1/airports/{code}', { params: { path: { code: airport } } })
      if (error) throw new Error(error.detail ?? 'Could not load the airport')
      return data
    },
  })
  const starts = (detail.data?.places ?? []).filter((p) => p.kind !== 'gate')
  // The first choice has focus: From where I am while it shows, else the first starting point.
  const hereButton = useFocusOnMount<HTMLButtonElement>(!!gate && !!here)
  const first = useFocusOnMount<HTMLButtonElement>(!!gate && starts.length > 0 && !here)

  return (
    <Screen title={gate ? `${gate.name}: from where?` : `${airport}: your gate`}>
      {!gate && <GateForm airport={airport} label="Your gate" onPlace={onGate} autoFocus />}
      {!gate && waiting && <p className="text-dim">{waiting}</p>}
      {gate && (
        <>
          <p className="text-dim">
            {gate.area}.{' '}
            <button type="button" className="underline" onClick={() => onGate(null)}>
              Change gate
            </button>
            {onTrip && (
              <>
                {' '}
                <button type="button" className="underline" onClick={onTrip}>
                  Trip
                </button>
              </>
            )}
            {waiting && <> {waiting}</>}
          </p>
          {detail.isError && <p role="alert">{detail.error.message}</p>}
          <ul className="flex flex-col gap-1">
            {here && (
              <li>
                <button
                  type="button"
                  className="choice"
                  ref={hereButton}
                  onClick={() => onStart({ id: HERE, name: 'Where you are', kind: 'checkpoint', area: here.area, at: here.at })}
                >
                  From where I am
                  <span className="text-dim ml-3">{here.area}</span>
                </button>
              </li>
            )}
            {starts.map((p, i) => (
              <li key={p.id}>
                <button type="button" className="choice" ref={i === 0 ? first : undefined} onClick={() => onStart(p)}>
                  {p.name}
                </button>
              </li>
            ))}
          </ul>
          <GateForm airport={airport} label="Or a gate" onPlace={onStart} />
        </>
      )}
    </Screen>
  )
}
