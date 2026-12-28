import { createContext, useContext } from 'react'
import createClient from 'openapi-fetch'
import type { components, paths } from './schema'

export type Place = components['schemas']['Place']
export type AirportDetail = components['schemas']['AirportDetail']
export type Route = components['schemas']['Route']
export type GateNotFound = components['schemas']['GateNotFound']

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
