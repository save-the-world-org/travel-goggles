import { useQuery } from '@tanstack/react-query'
import { useClient } from './api/client'
import { Screen } from './Screen'
import { useFocusOnMount } from './focus'

export function AirportStep({ onChoose }: { onChoose: (code: string) => void }) {
  const client = useClient()
  const airports = useQuery({
    queryKey: ['airports'],
    queryFn: async () => {
      const { data, error } = await client.GET('/v1/airports')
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
            </button>
          </li>
        ))}
      </ul>
    </Screen>
  )
}
