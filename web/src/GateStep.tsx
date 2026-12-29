import { useState, type FormEvent } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { useClient, type Client, type GateNotFound, type Place } from './api/client'
import { Screen } from './Screen'
import { useFocusOnMount } from './focus'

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
  onGate: (p: Place | null) => void
  onStart: (p: Place) => void
  // onTrip opens the trip card; without it, there is no Trip button.
  onTrip?: () => void
}) {
  const { airport, gate, onGate, onStart, onTrip } = props
  const client = useClient()
  const detail = useQuery({
    queryKey: ['airport', airport],
    queryFn: async () => {
      const { data, error } = await client.GET('/v1/airports/{code}', { params: { path: { code: airport } } })
      if (error) throw new Error(error.detail ?? 'Could not load the airport')
      return data
    },
  })
  const starts = (detail.data?.places ?? []).filter((p) => p.kind !== 'gate')
  const first = useFocusOnMount<HTMLButtonElement>(!!gate && starts.length > 0)

  return (
    <Screen title={gate ? `${gate.name}: from where?` : `${airport}: your gate`}>
      {!gate && <GateForm airport={airport} label="Your gate" onPlace={onGate} autoFocus />}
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
          </p>
          {detail.isError && <p role="alert">{detail.error.message}</p>}
          <ul className="flex flex-col gap-1">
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
