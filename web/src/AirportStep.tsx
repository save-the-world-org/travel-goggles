import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useClient, useFeatures } from './api/client'
import { Screen } from './Screen'
import { useFocusOnMount } from './focus'
import { PhonePanel, type PhoneLocation } from './PhoneLocation'

// Rounded to about 100 m, so a phone moving inside the terminal doesn't reload the list on every poll.
const near = (deg: number) => Math.round(deg * 1000) / 1000

// AirportStep lists the airports, nearest first while phone shares a position. phone is the pairing with the phone,
// which App holds so later steps, the walking view among them, keep it. onWaiting, behind WAITING_VIEW, opens the
// waiting view.
export function AirportStep({
  onChoose,
  phone,
  onWaiting,
}: {
  onChoose: (code: string) => void
  phone: PhoneLocation
  onWaiting?: () => void
}) {
  const client = useClient()
  const { phoneLocation } = useFeatures()
  const at = phone.position && !phone.expired ? { lat: near(phone.position.lat), lon: near(phone.position.lon) } : null
  const airports = useQuery({
    queryKey: ['airports', at?.lat, at?.lon],
    placeholderData: keepPreviousData,
    queryFn: async () => {
      const { data, error } = await client.GET('/v1/airports', at ? { params: { query: at } } : {})
      if (error) throw new Error(error.detail ?? 'Could not load the airports')
      return data.items ?? []
    },
  })
  const first = useFocusOnMount<HTMLButtonElement>(!!airports.data)

  return (
    <Screen title="Choose airport">
      {airports.isPending && <p className="text-dim">Loading airports…</p>}
      {airports.isError && <p role="alert">{airports.error.message}</p>}
      <ul className="flex flex-col gap-2">
        {airports.data?.map((a, i) => (
          <li key={a.code}>
            <button
              type="button"
              className="choice"
              ref={i === 0 ? first : undefined}
              onClick={() => onChoose(a.code)}
            >
              <span className="text-2xl font-bold">{a.code}</span>
              <span className="text-dim ml-3">{a.name}</span>
              {at && <span className="ml-3">{a.distanceKm == null ? '—' : `${a.distanceKm.toFixed(1)} km`}</span>}
            </button>
          </li>
        ))}
      </ul>
      {phoneLocation && phone.pairing && (
        <PhonePanel code={phone.pairing.code} on={!!at} expired={phone.expired} />
      )}
      {phoneLocation && (!phone.pairing || phone.expired) && (
        <button type="button" className="choice" onClick={() => void phone.pair()}>
          Use my phone's location
        </button>
      )}
      {phone.error && <p role="alert">{phone.error}</p>}
      {onWaiting && (
        <button type="button" className="choice" onClick={onWaiting}>
          Waiting
        </button>
      )}
    </Screen>
  )
}
