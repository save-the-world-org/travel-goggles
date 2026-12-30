import { useQuery } from '@tanstack/react-query'
import { HERE, useClient, useFeatures, useRoute, type Place } from './api/client'
import { distance, minutes, UNKNOWN } from './format'
import { MapView } from './MapView'
import { Screen } from './Screen'
import { useFocusOnMount } from './focus'
import { boardingVerdict, useNow } from './trip'

// departure is the trip card's "HH:MM", read from the glasses; without one there is no boarding line. onWalk, behind
// WALKING_VIEW, opens the walking view again.
export function Directions(props: {
  airport: string
  from: Place
  to: Place
  // token is the pairing's, which a route from where the phone is needs.
  token?: string | null
  departure?: string | null
  onWalk?: () => void
  // onWaiting, behind WAITING_VIEW, opens the waiting view.
  onWaiting?: () => void
}) {
  const { airport, from, to, token, departure, onWalk, onWaiting } = props
  const here = from.id === HERE
  const now = useNow()
  const client = useClient()
  const detail = useQuery({
    queryKey: ['airport', airport],
    queryFn: async () => {
      const { data, error } = await client.GET('/v1/airports/{code}', { params: { path: { code: airport } } })
      if (error) throw new Error(error.detail ?? 'Could not load the airport')
      return data
    },
  })
  const route = useRoute(airport, from.id, to.id, token)
  const r = route.data
  const legs = r?.legs ?? []
  const back = useFocusOnMount<HTMLButtonElement>()
  // The real map, behind OPEN_MAP; the server falls back to the schematic when OpenStreetMap can't be had.
  const { openMap } = useFeatures()
  const real = openMap && detail.data?.mapSource === 'openstreetmap'
  // Behind OPEN_MAP_ROUTE the route runs through the gates where OpenStreetMap puts them, and says so.
  const placed = real && r?.placement === 'openstreetmap'

  return (
    <Screen title={here ? `From where you are to ${to.name}` : `To ${to.name}`}>
      <MapView outlines={detail.data?.outlines ?? []} legs={legs} gates={real ? (detail.data?.mapGates ?? []) : []} />
      {real && detail.data?.mapCredit && <p className="text-dim -mt-2 text-xs">{detail.data.mapCredit}</p>}
      {route.isError && <p role="alert">{route.error.message}</p>}
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 text-lg">
        <dt className="text-dim">On foot</dt>
        <dd>{r ? distance(r.walkFeet, r.walkMetres) : UNKNOWN}</dd>
        <dt className="text-dim">Time</dt>
        <dd>{r ? minutes(r.minutes) : UNKNOWN}</dd>
        {departure && (
          <>
            <dt className="text-dim">Boarding</dt>
            <dd>{boardingVerdict(now, departure, r?.minutes) ?? UNKNOWN}</dd>
          </>
        )}
      </dl>
      <ol className="flex list-decimal flex-col gap-1 pl-6">
        {legs.map((l, i) => (
          <li key={i}>{l.step}</li>
        ))}
      </ol>
      <div className="mt-auto flex gap-2">
        {onWalk && (
          <button type="button" className="choice" onClick={onWalk}>
            Walk
          </button>
        )}
        {onWaiting && (
          <button type="button" className="choice" onClick={onWaiting}>
            Waiting
          </button>
        )}
        <button type="button" className="choice" ref={back} onClick={() => history.back()}>
          Back
        </button>
      </div>
      <p className="text-dim text-xs">
        {here ? 'From where you are, on an estimated map.' : `From ${from.name}.`}{' '}
        {placed
          ? 'Map, gates and distances from OpenStreetMap'
          : real
            ? 'Map from OpenStreetMap; route drawn on it'
            : 'Map is a schematic, not surveyed'}
        ; times assume 1.3 m/s.
      </p>
    </Screen>
  )
}
