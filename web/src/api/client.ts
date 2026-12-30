import { createContext, useContext } from 'react'
import { useQuery } from '@tanstack/react-query'
import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

export type Place = components['schemas']['Place']
export type AirportDetail = components['schemas']['AirportDetail']
export type Route = components['schemas']['Route']
export type GateNotFound = components['schemas']['GateNotFound']
export type NewPairing = components['schemas']['NewPairing']
export type SharedPosition = components['schemas']['SharedPosition']

// fetch is looked up on each call, so tests can stub it.
export function newClient(fetchFn: typeof fetch = (input, init) => fetch(input, init)) {
  return createClient<paths>({ baseUrl: window.location.origin, fetch: fetchFn })
}

export type Client = ReturnType<typeof newClient>

export const ClientContext = createContext<Client | null>(null)

export function useClient(): Client {
  const c = useContext(ClientContext)
  if (!c) throw new Error('ClientContext is not provided')
  return c
}

export type Features = components['schemas']['Features']

// useFeatures answers the release flags. Until they load, or when they cannot, every flag is off.
export function useFeatures(): Features {
  const client = useClient()
  const q = useQuery({
    queryKey: ['features'],
    queryFn: async () => {
      const { data, error } = await client.GET('/v1/features')
      if (!data) throw new Error(error?.detail ?? 'Could not load the features')
      return data
    },
    staleTime: Infinity,
  })
  return {
    tripCard: q.data?.tripCard === true,
    openMap: q.data?.openMap === true,
    phoneLocation: q.data?.phoneLocation === true,
  }
}
