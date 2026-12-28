import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen, waitFor } from '@testing-library/preact'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App } from './App'
import { ClientContext, newClient } from './api/client'

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

const east = { id: 'sec-east', name: 'Main Terminal security (East)', kind: 'checkpoint', area: 'Main Terminal', at: [110, 0] }
const b41 = { id: 'gate-b41', name: 'Gate B41', kind: 'gate', area: 'Concourse B', at: [-309, 600] }

// A stand-in for the API, answering as the Go service does.
function api(req: Request): Response {
  const url = new URL(req.url)
  switch (url.pathname) {
    case '/v1/airports':
      return json(200, { items: [{ code: 'IAD', name: 'Washington Dulles International', city: 'Dulles, Virginia' }] })
    case '/v1/airports/IAD':
      return json(200, {
        code: 'IAD', name: '', city: '', source: '', trainSource: '',
        outlines: [{ name: 'Main Terminal', points: [[-190, -45], [190, 45]] }],
        places: [east, b41],
      })
    case '/v1/airports/IAD/gates/B41':
      return json(200, b41)
    case '/v1/airports/IAD/gates/Z99':
      return json(404, { status: 404, title: 'Not Found', detail: 'gate Z99 is not known at IAD', suggestions: ['B69', 'B59', 'B49'] })
    case '/v1/airports/IAD/route':
      return json(200, {
        from: east.name, to: b41.name, walkMetres: 199.4, walkFeet: 654.2, walkMinutes: 3, trainMinutes: 3, minutes: 6,
        legs: [
          { train: false, metres: 150.4, path: [[110, 0], [0, 35], [0, 70]], step: 'Walk 493 ft (150 m) to AeroTrain, Main Terminal station' },
          { train: true, metres: 573, rideMinutes: 3, path: [[0, 70], [-300, 640]], step: 'Take the AeroTrain to Concourse B (about 3 min)' },
          { train: false, metres: 49, path: [[-300, 640], [-309, 600]], step: 'Walk 161 ft (49 m) to Gate B41' },
        ],
      })
  }
  return json(404, { status: 404, detail: 'not found' })
}

function renderApp() {
  const queries = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={queries}>
      <ClientContext.Provider value={newClient()}>
        <App />
      </ClientContext.Provider>
    </QueryClientProvider>,
  )
}

describe('App', () => {
  beforeEach(() => {
    history.replaceState(null, '')
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => api(input)))
  })
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  it('opens on Choose airport with IAD focused, and Enter alone opens it', async () => {
    const user = userEvent.setup()
    renderApp()
    expect(screen.getByRole('heading', { name: 'Choose airport' })).toBeTruthy()
    const iad = await screen.findByRole('button', { name: /IAD/ })
    await waitFor(() => expect(document.activeElement).toBe(iad))
    await user.keyboard('{Enter}')
    expect(await screen.findByRole('heading', { name: 'IAD: your gate' })).toBeTruthy()
  })

  it('says an unknown gate is not known and suggests the closest, then accepts B41', async () => {
    const user = userEvent.setup()
    renderApp()
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    const gate = await screen.findByLabelText('Your gate')
    await waitFor(() => expect(document.activeElement).toBe(gate))
    await user.type(gate, 'Z99{Enter}')
    expect((await screen.findByRole('alert')).textContent).toContain("Gate Z99 isn't known at IAD")
    expect(screen.getByRole('button', { name: 'B69' })).toBeTruthy()

    await user.clear(gate)
    await user.type(gate, 'B41{Enter}')
    expect(await screen.findByRole('heading', { name: 'Gate B41: from where?' })).toBeTruthy()
  })

  it('shows — for the distance and time when the route cannot be found', async () => {
    const user = userEvent.setup()
    const ok = api
    vi.stubGlobal('fetch', vi.fn(async (input: Request) =>
      new URL(input.url).pathname.endsWith('/route') ? json(422, { status: 422, detail: 'no walking route' }) : ok(input)))
    renderApp()
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await user.click(await screen.findByRole('button', { name: east.name }))

    expect((await screen.findByRole('alert')).textContent).toContain('no walking route')
    expect(screen.getAllByText('—')).toHaveLength(2)
  })

  it('shows the route, distance, time and AeroTrain step, and Back returns to the gate step', async () => {
    const user = userEvent.setup()
    const start = history.length
    renderApp()
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await user.click(await screen.findByRole('button', { name: east.name }))

    expect(await screen.findByText('Take the AeroTrain to Concourse B (about 3 min)')).toBeTruthy()
    expect(screen.getByText('654 ft (199 m)')).toBeTruthy()
    expect(screen.getByText('about 6 min')).toBeTruthy()
    expect(screen.getAllByTestId('route-line')).toHaveLength(3)
    // Home, gate, directions: one history entry per screen.
    expect(history.length - start).toBe(2)

    await user.click(screen.getByRole('button', { name: 'Back' }))
    expect(await screen.findByRole('heading', { name: 'Gate B41: from where?' })).toBeTruthy()
  })
})
