import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor, within } from '@testing-library/preact'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { AirportStep } from './AirportStep'
import { ClientContext, newClient } from './api/client'
import { usePhoneLocation } from './PhoneLocation'

// WithPhone holds the pairing, as App does.
function WithPhone() {
  return <AirportStep onChoose={() => {}} phone={usePhoneLocation()} />
}

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

const IAD = { code: 'IAD', name: 'Washington Dulles International', city: 'Dulles, Virginia' }
const DFW = { code: 'DFW', name: 'Dallas Fort Worth International', city: 'Dallas, Texas' }

// What the stand-in API answers: the PHONE_LOCATION flag and the phone's shared position, if any.
let phoneLocation = false
let shared: { lat: number; lon: number } | null = null
let calls: Request[] = []

function api(req: Request): Response {
  calls.push(req)
  const url = new URL(req.url)
  switch (`${req.method} ${url.pathname}`) {
    case 'GET /v1/features':
      return json(200, { tripCard: false, phoneLocation })
    case 'GET /v1/airports':
      if (url.searchParams.has('lat')) {
        return json(200, { items: [{ ...IAD, distanceKm: 1 }, { ...DFW, distanceKm: 1702.3 }] })
      }
      return json(200, { items: [DFW, IAD] })
    case 'POST /v1/pairings':
      return json(201, { code: 'K7M3QX', token: 'glasses-only', expiresAt: '2026-12-29T09:15:00Z' })
    case 'GET /v1/pairing/position':
      if (req.headers.get('X-Pairing-Token') !== 'glasses-only') return json(401, { status: 401, detail: 'token' })
      return shared
        ? json(200, { ...shared, accuracy: 10, at: '2026-12-29T09:00:00Z' })
        : json(404, { status: 404, detail: 'the phone is not sharing its location' })
  }
  return json(404, { status: 404, detail: 'not found' })
}

function renderStep() {
  const queries = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={queries}>
      <ClientContext.Provider value={newClient()}>
        <WithPhone />
      </ClientContext.Provider>
    </QueryClientProvider>,
  )
}

const codes = () => screen.getAllByRole('button', { name: /^(IAD|DFW)/ }).map((b) => b.textContent?.slice(0, 3))

describe('AirportStep and the phone location', () => {
  beforeEach(() => {
    phoneLocation = false
    shared = null
    calls = []
    history.replaceState(null, '')
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => api(input)))
  })
  afterEach(() => {
    cleanup()
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('shows no share button with the flag off, and the usual order', async () => {
    renderStep()
    await screen.findByRole('button', { name: /IAD/ })
    await waitFor(() => expect(calls.some((c) => c.url.endsWith('/v1/features'))).toBe(true))
    expect(screen.queryByRole('button', { name: "Use my phone's location" })).toBeNull()
    expect(codes()).toEqual(['DFW', 'IAD'])
  })

  it('shows a code and the phone page address on Enter, with no history entry', async () => {
    phoneLocation = true
    const user = userEvent.setup()
    renderStep()
    const share = await screen.findByRole('button', { name: "Use my phone's location" })
    // The screen focuses its first airport once the list loads; the traveler then moves down to the button.
    await waitFor(() => expect(document.activeElement?.textContent).toMatch(/^DFW/))
    const before = history.length
    share.focus()
    await user.keyboard('{Enter}')
    const panel = await screen.findByRole('region', { name: 'Phone location' })
    expect(within(panel).getByText('K7M3QX')).toBeTruthy()
    expect(panel.textContent).toContain(`${location.host}/phone.html`)
    expect(within(panel).getByRole('status').textContent).toBe('Location off')
    expect(history.length).toBe(before)
    // The token is never in an address.
    expect(calls.some((c) => c.url.includes('glasses-only'))).toBe(false)
  })

  it('puts the nearest airport first with distances once the phone shares, and goes back when it stops', async () => {
    phoneLocation = true
    const user = userEvent.setup()
    renderStep()
    await user.click(await screen.findByRole('button', { name: "Use my phone's location" }))
    await screen.findByText('Location off')
    expect(codes()).toEqual(['DFW', 'IAD'])

    shared = { lat: 38.9531, lon: -77.4565 }
    expect(await screen.findByText('Location from your phone', {}, { timeout: 7000 })).toBeTruthy()
    await waitFor(() => expect(codes()).toEqual(['IAD', 'DFW']))
    expect(screen.getByRole('button', { name: /IAD/ }).textContent).toContain('1.0 km')
    expect(screen.getByRole('button', { name: /DFW/ }).textContent).toContain('1702.3 km')
    const near = calls.find((c) => new URL(c.url).searchParams.has('lat'))!
    expect(new URL(near.url).search).toBe('?lat=38.953&lon=-77.456')

    shared = null
    expect(await screen.findByText('Location off', {}, { timeout: 7000 })).toBeTruthy()
    await waitFor(() => expect(codes()).toEqual(['DFW', 'IAD']))
    expect(screen.getByRole('button', { name: /IAD/ }).textContent).not.toContain('km')
  }, 20_000)
})
