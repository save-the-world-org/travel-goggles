import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useClient, type NewPairing, type SharedPosition } from './api/client'

// How often the glasses ask for the phone's position while paired.
export const POLL_MS = 5_000

type Pairing = Pick<NewPairing, 'code' | 'token'>

// usePhoneLocation holds the pairing with the phone and polls its position. Both live in memory only: a reload
// forgets them. position is null while the phone shares nothing; expired is true once the pairing has lapsed.
export function usePhoneLocation() {
  const client = useClient()
  const [pairing, setPairing] = useState<Pairing | null>(null)
  const [error, setError] = useState<string | null>(null)

  const pair = async () => {
    setError(null)
    const { data, error } = await client.POST('/v1/pairings')
    if (!data) {
      setError(error?.detail ?? 'Could not make a code')
      return
    }
    setPairing({ code: data.code, token: data.token })
  }

  const position = useQuery({
    queryKey: ['phone-position', pairing?.token],
    enabled: !!pairing,
    refetchInterval: POLL_MS,
    retry: false,
    queryFn: async (): Promise<SharedPosition | null> => {
      const { data, response } = await client.GET('/v1/pairing/position', {
        params: { header: { 'X-Pairing-Token': pairing!.token } },
      })
      if (data) return data
      if (response.status === 401) throw new Error('expired')
      return null
    },
  })

  return {
    pairing,
    pair,
    error,
    position: position.data ?? null,
    expired: position.isError,
  }
}

// PhoneLocation is the pairing and position usePhoneLocation answers. App holds it, so the walking view reads the
// same pairing the airport step made.
export type PhoneLocation = ReturnType<typeof usePhoneLocation>

// PhonePanel shows the code and the phone page's address, and whether the phone's location is on.
export function PhonePanel({ code, on, expired }: { code: string; on: boolean; expired: boolean }) {
  return (
    <section aria-label="Phone location" className="rounded-choice border-2 border-dim p-3">
      {expired ? (
        <p role="status">The code has expired. Make a new one to share your phone's location.</p>
      ) : (
        <>
          <p>
            On your phone, open <span className="font-bold break-all">{location.host}/phone.html</span> and type
          </p>
          <p className="text-accent my-1 text-4xl font-bold tracking-[0.3em]" aria-label={`Code ${code.split('').join(' ')}`}>
            {code}
          </p>
          <p role="status" className={on ? 'text-accent' : 'text-dim'}>
            {on ? 'Location from your phone' : 'Location off'}
          </p>
        </>
      )}
    </section>
  )
}
