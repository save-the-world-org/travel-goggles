import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, render, screen, waitFor } from '@testing-library/preact'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { App } from './App'
import { ClientContext, newClient } from './api/client'
import { clearTrip, loadTrip, saveTrip } from './trip'

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

const east = { id: 'sec-east', name: 'Main Terminal security (East)', kind: 'checkpoint', area: 'Main Terminal', at: [110, 0] }
const b41 = { id: 'gate-b41', name: 'Gate B41', kind: 'gate', area: 'Concourse B', at: [-309, 600] }

// The TRIP_CARD flag, as GET /v1/features answers it.
let tripCard = false
// The OPEN_MAP flag, and whether the server could line up OpenStreetMap's outlines.
let openMap = false
let fromOSM = false
// The OPEN_MAP_ROUTE flag: with the map lined up, the route runs through the gates where OpenStreetMap puts them.
let openMapRoute = false
// The WALKING_VIEW flag.
let walkingView = false
// The PHONE_LOCATION and START_FROM_HERE flags, and whether the paired phone is sharing a spot near a walkway.
let phoneLocation = false
let startFromHere = false
let sharing = false
let far = false
const token = 'glasses-token-1'
// The TURN_BY_LOCATION flag, and the position the phone shares as the traveler walks, if any.
let turnByLocation = false
let shared: { lat: number; lon: number; accuracy: number } | null = null
// The WAITING_VIEW flag.
let waitingView = false
// The BOARDING_VIEW flag.
let boardingView = false
// The CABIN_OVERVIEW flag.
let cabinOverview = false

// The turns' real-world positions with TURN_BY_LOCATION on: due north of one another, a thousandth of a degree of
// latitude being about 111 m.
const turnAt = [38.95, 38.951, 38.956, 38.9564].map((lat) => ({ lat, lon: -77.45 }))
// north is a fix m metres north of the first turn.
const north = (m: number, accuracy = 10) => ({ lat: 38.95 + m / 111195, lon: -77.45, accuracy })

// A stand-in for the API, answering as the Go service does.
function api(req: Request): Response {
  const url = new URL(req.url)
  const paired = req.headers.get('X-Pairing-Token') === token
  switch (url.pathname) {
    case '/v1/features':
      return json(200, { tripCard, openMap, openMapRoute, walkingView, phoneLocation, startFromHere, turnByLocation, waitingView, boardingView, cabinOverview })
    case '/v1/pairings':
      return json(201, { code: 'K7M3QX', token, expiresAt: '2026-12-30T12:15:00Z' })
    case '/v1/pairing/position':
      if (!paired) return json(401, { status: 401, detail: 'send the token' })
      if (shared) return json(200, { ...shared, at: '2026-12-30T12:00:00Z' })
      return sharing
        ? json(200, { lat: 38.954, lon: -77.448, accuracy: 10, at: '2026-12-30T12:00:00Z' })
        : json(404, { status: 404, detail: 'the phone is not sharing its location' })
    case '/v1/airports/IAD/here':
      if (!paired) return json(401, { status: 401, detail: 'send the token' })
      if (far) return json(404, { status: 404, detail: 'the phone is more than 100 m from every walkway at IAD' })
      return sharing
        ? json(200, { at: [100, 8], area: 'Main Terminal', walkwayMetres: 4 })
        : json(404, { status: 404, detail: 'the phone is not sharing its location' })
    case '/v1/airports':
      return json(200, { items: [{ code: 'IAD', name: 'Washington Dulles International', city: 'Dulles, Virginia' }] })
    case '/v1/airports/IAD':
      return json(200, {
        code: 'IAD', name: '', city: '', source: '', trainSource: '',
        ...(openMap && fromOSM
          ? {
              mapSource: 'openstreetmap', mapCredit: '© OpenStreetMap contributors', mapGates: [[-305, 602], [-280, 601]],
              outlines: [
                { name: 'Main Terminal', points: [[-180, -40], [-60, -52], [185, -38], [190, 44], [-182, 47]] },
                { name: 'Concourse B', points: [[-660, 585], [-20, 582], [-18, 622], [-662, 620]] },
              ],
            }
          : { mapSource: 'schematic', outlines: [{ name: 'Main Terminal', points: [[-190, -45], [190, 45]] }] }),
        places: [east, b41],
      })
    case '/v1/airports/IAD/gates/B41':
      return json(200, b41)
    case '/v1/airports/IAD/gates/Z99':
      return json(404, { status: 404, title: 'Not Found', detail: 'gate Z99 is not known at IAD', suggestions: ['B69', 'B59', 'B49'] })
    case '/v1/airports/IAD/route':
      if (url.searchParams.get('from') === 'here') {
        if (!paired) return json(401, { status: 401, detail: 'send the token' })
        return json(200, {
          from: 'Where you are', to: b41.name, walkMetres: 104.8, walkFeet: 343.8, walkMinutes: 2, trainMinutes: 3, minutes: 5,
          legs: [
            { train: false, metres: 55.8, path: [[100, 8], [0, 35], [0, 70]], step: 'Walk 183 ft (56 m) to AeroTrain, Main Terminal station' },
            { train: true, metres: 573, rideMinutes: 3, path: [[0, 70], [-300, 640]], step: 'Take the AeroTrain to Concourse B (about 3 min)' },
            { train: false, metres: 49, path: [[-300, 640], [-309, 600]], step: 'Walk 161 ft (49 m) to Gate B41' },
          ],
          turns: [
            { direction: 'right', metres: 20.8, feet: 68.2, step: 'Turn right' },
            { direction: 'train', metres: 35, feet: 114.8, rideMinutes: 3, step: 'Train to Concourse B, about 3 min' },
            { direction: 'left', metres: 40, feet: 131.2, step: 'Turn left' },
            { direction: 'arrive', metres: 9, feet: 29.5, step: 'Gate B41' },
          ],
        })
      }
      return json(200, {
        from: east.name, to: b41.name, walkMinutes: 3, trainMinutes: 3, minutes: 6,
        ...(openMap && fromOSM && openMapRoute
          ? { walkMetres: 230, walkFeet: 754.6, placement: 'openstreetmap' }
          : { walkMetres: 199.4, walkFeet: 654.2, placement: 'schematic' }),
        legs: [
          { train: false, metres: 150.4, path: [[110, 0], [0, 35], [0, 70]], step: 'Walk 493 ft (150 m) to AeroTrain, Main Terminal station' },
          { train: true, metres: 573, rideMinutes: 3, path: [[0, 70], [-300, 640]], step: 'Take the AeroTrain to Concourse B (about 3 min)' },
          { train: false, metres: 49, path: [[-300, 640], [-309, 600]], step: 'Walk 161 ft (49 m) to Gate B41' },
        ],
        turns: [
          { direction: 'right', metres: 115.4, feet: 378.7, step: 'Turn right' },
          { direction: 'train', metres: 35, feet: 114.8, rideMinutes: 3, step: 'Train to Concourse B, about 3 min' },
          { direction: 'left', metres: 40, feet: 131.2, step: 'Turn left' },
          { direction: 'arrive', metres: 9, feet: 29.5, step: 'Gate B41' },
        ].map((t, i) => (turnByLocation ? { ...t, ...turnAt[i] } : t)),
      })
  }
  return json(404, { status: 404, detail: 'not found' })
}

// queries is the rendered app's cache, so a test can run the next position poll at once instead of in 5 s.
let queries: QueryClient

function renderApp() {
  queries = new QueryClient({ defaultOptions: { queries: { retry: false } } })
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

describe('Open map', () => {
  beforeEach(() => {
    history.replaceState(null, '')
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => api(input)))
  })
  afterEach(() => {
    cleanup()
    openMap = false
    fromOSM = false
    openMapRoute = false
    vi.unstubAllGlobals()
  })

  async function toDirections() {
    const user = userEvent.setup()
    renderApp()
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await user.click(await screen.findByRole('button', { name: east.name }))
    await screen.findByText('about 6 min')
    await waitFor(() => expect(screen.getAllByTestId('outline').length).toBeGreaterThan(0))
  }

  const footnote = 'From Main Terminal security (East). Map is a schematic, not surveyed; times assume 1.3 m/s.'

  it.each([
    ['with OPEN_MAP off', false, true],
    ['with OPEN_MAP on but OpenStreetMap out of reach', true, false],
  ])('%s, shows the schematic, its footnote and no credit', async (_, on, osm) => {
    openMap = on
    fromOSM = osm
    await toDirections()
    expect(screen.getByText(footnote)).toBeTruthy()
    expect(screen.queryByText('© OpenStreetMap contributors')).toBeNull()
    expect(screen.getAllByTestId('outline')).toHaveLength(1)
    expect(screen.queryAllByTestId('map-gate')).toHaveLength(0)
  })

  it('with OPEN_MAP on, draws the real outlines and gates unfilled, credits OpenStreetMap and drops "schematic"', async () => {
    openMap = true
    fromOSM = true
    await toDirections()
    expect(await screen.findByText('© OpenStreetMap contributors')).toBeTruthy()
    expect(screen.queryByText(/schematic/)).toBeNull()
    expect(screen.getByText(/Map from OpenStreetMap/)).toBeTruthy()
    const outlines = screen.getAllByTestId('outline')
    expect(outlines).toHaveLength(2)
    for (const o of outlines) expect(o.getAttribute('class')).toContain('fill-none')
    expect(screen.getAllByTestId('map-gate')).toHaveLength(2)
    expect(screen.getAllByTestId('route-line')).toHaveLength(3)
    // No extra controls: Back is still the only button, and it still goes back.
    expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual(['Back'])
    await userEvent.setup().click(screen.getByRole('button', { name: 'Back' }))
    expect(await screen.findByRole('heading', { name: 'Gate B41: from where?' })).toBeTruthy()
  })

  it('with OPEN_MAP_ROUTE on and the gates placed, shows the real distance and says it comes from OpenStreetMap', async () => {
    openMap = true
    fromOSM = true
    openMapRoute = true
    await toDirections()
    expect(screen.getByText('755 ft (230 m)')).toBeTruthy()
    expect(
      screen.getByText('From Main Terminal security (East). Map, gates and distances from OpenStreetMap; times assume 1.3 m/s.'),
    ).toBeTruthy()
    expect(screen.queryByText(/schematic/)).toBeNull()
    expect(screen.getByText('© OpenStreetMap contributors')).toBeTruthy()
  })

  it('with OPEN_MAP_ROUTE on but OpenStreetMap out of reach, keeps the schematic footnote and no credit', async () => {
    openMap = true
    openMapRoute = true
    await toDirections()
    expect(screen.getByText('654 ft (199 m)')).toBeTruthy()
    expect(screen.getByText(footnote)).toBeTruthy()
    expect(screen.queryByText('© OpenStreetMap contributors')).toBeNull()
  })
})

describe('Walking view', () => {
  beforeEach(() => {
    history.replaceState(null, '')
    clearTrip()
    walkingView = true
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => api(input)))
  })
  afterEach(() => {
    cleanup()
    clearTrip()
    walkingView = false
    tripCard = false
    vi.unstubAllGlobals()
  })

  // start picks IAD, B41 and East security by keyboard, once the flags have loaded.
  async function start(user: ReturnType<typeof userEvent.setup>) {
    renderApp()
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await user.click(await screen.findByRole('button', { name: east.name }))
  }

  const turnShown = async (word: string, ft: string) => {
    await waitFor(() => expect(screen.getByTestId('turn').textContent).toBe(word))
    expect(screen.getByTestId('turn-feet').textContent).toBe(ft)
  }

  it('with WALKING_VIEW off, starting a route shows the map and no Walk button', async () => {
    walkingView = false
    await start(userEvent.setup())
    expect(await screen.findByText('about 6 min')).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Walk' })).toBeNull()
    expect(screen.queryByTestId('turn')).toBeNull()
  })

  it('opens on start with the first turn and its feet, Next focused, and the gate dim beneath', async () => {
    const before = history.length
    await start(userEvent.setup())
    expect(await screen.findByRole('heading', { name: 'Walking to Gate B41' })).toBeTruthy()
    await turnShown('Right', '379 ft')
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Next' })))
    expect(screen.getByText('Gate B41').className).toContain('text-dim')
    expect(screen.queryByText('about 6 min')).toBeNull()
    // Home, gate, directions, walking: four entries, within the host's five.
    expect(history.length - before).toBe(3)
  })

  it('moves on with each press, says the train ride, and at the last turn shows the gate with no Next', async () => {
    const user = userEvent.setup()
    await start(user)
    await turnShown('Right', '379 ft')
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Next' })))
    await user.keyboard('{Enter}')
    await turnShown('Train to Concourse B, about 3 min', '115 ft')
    await user.keyboard('{Enter}')
    await turnShown('Left', '131 ft')
    await user.keyboard('{Enter}')
    await turnShown('Gate B41', '30 ft')
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull()
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Map' })))
  })

  it.each([
    ['Back', () => history.back()],
    ['the Map button', () => screen.getByRole('button', { name: 'Map' }).click()],
  ])('%s shows the map, and Walk returns at the same turn without adding history', async (_, back) => {
    const user = userEvent.setup()
    const before = history.length
    await start(user)
    await turnShown('Right', '379 ft')
    await user.click(screen.getByRole('button', { name: 'Next' }))
    await turnShown('Train to Concourse B, about 3 min', '115 ft')

    back()
    expect(await screen.findByRole('heading', { name: 'To Gate B41' })).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Walk' }))
    await turnShown('Train to Concourse B, about 3 min', '115 ft')
    expect(history.length - before).toBe(3)
  })

  it.each([
    ['with a flight saved', true, 'UA 924', 'UA 924 · Gate B41'],
    ['with no flight saved', true, '', 'Gate B41'],
    ['with TRIP_CARD off', false, 'UA 924', 'Gate B41'],
  ])('%s, the dim line reads %4$s', async (_, card, flight, line) => {
    tripCard = card
    saveTrip({ departure: '', code: '', flight })
    await start(userEvent.setup())
    await turnShown('Right', '379 ft')
    expect(screen.getByText(line).className).toContain('text-dim')
    expect(screen.queryByText(/UA 924/)).toBe(card && flight ? screen.getByText(line) : null)
  })

  it('shows — when the route cannot be found', async () => {
    vi.stubGlobal('fetch', vi.fn(async (input: Request) =>
      new URL(input.url).pathname.endsWith('/route') ? json(422, { status: 422, detail: 'no walking route' }) : api(input)))
    await start(userEvent.setup())
    expect((await screen.findByRole('alert')).textContent).toContain('no walking route')
    expect(screen.getByTestId('turn').textContent).toBe('—')
    expect(screen.getByTestId('turn-feet').textContent).toBe('—')
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull()
  })
})

describe('Walking by location', () => {
  beforeEach(() => {
    history.replaceState(null, '')
    clearTrip()
    walkingView = phoneLocation = turnByLocation = true
    shared = null
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => api(input)))
  })
  afterEach(() => {
    cleanup()
    walkingView = phoneLocation = turnByLocation = false
    shared = null
    vi.unstubAllGlobals()
  })

  // start pairs the phone on the airport step, then picks IAD, B41 and East security.
  async function start(user: ReturnType<typeof userEvent.setup>) {
    renderApp()
    await user.click(await screen.findByRole('button', { name: "Use my phone's location" }))
    await screen.findByRole('region', { name: 'Phone location' })
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await user.click(await screen.findByRole('button', { name: east.name }))
  }

  // send is the phone sending a position and the glasses' next poll, run at once.
  async function send(fix: typeof shared) {
    shared = fix
    await queries.refetchQueries({ queryKey: ['phone-position'] })
  }

  const turnShown = async (word: string, ft: string) => {
    await waitFor(() => {
      expect(screen.getByTestId('turn').textContent).toBe(word)
      expect(screen.getByTestId('turn-feet').textContent).toBe(ft)
    })
  }
  const nextFocused = () => waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Next' })))

  it('counts the feet down as the traveler walks and moves on by itself at each turn, never back', async () => {
    const user = userEvent.setup()
    shared = north(-100)
    await start(user)
    await turnShown('Right', '328 ft')
    await nextFocused()
    const entries = history.length

    await send(north(-50))
    await turnShown('Right', '164 ft')
    // Within 15 m of the turn: on to the train, the feet now to the station.
    await send(north(-10))
    await turnShown('Train to Concourse B, about 3 min', '398 ft')
    await nextFocused()
    // A fix back behind the turn moves nothing back.
    await send(north(-100))
    await turnShown('Train to Concourse B, about 3 min', '693 ft')
    // Past the station and the left turn, at the gate: the gate shows, with Map focused and no Next.
    await send(north(711.6))
    await turnShown('Gate B41', '0 ft')
    expect(screen.queryByRole('button', { name: 'Next' })).toBeNull()
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Map' })))
    expect(history.length).toBe(entries)

    // The position is never in an address; the token only in its header.
    const urls = vi.mocked(fetch).mock.calls.map(([req]) => (req as Request).url)
    expect(urls.some((u) => u.includes('38.9') || u.includes('77.4') || u.includes(token))).toBe(false)
  })

  it('Map and Walk return at the turn reached by location', async () => {
    const user = userEvent.setup()
    shared = north(-10)
    await start(user)
    await turnShown('Train to Concourse B, about 3 min', '398 ft')
    await user.click(screen.getByRole('button', { name: 'Map' }))
    expect(await screen.findByRole('heading', { name: 'To Gate B41' })).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Walk' }))
    await turnShown('Train to Concourse B, about 3 min', '398 ft')
  })

  it.each([
    ['no position is shared', null],
    ['the position is less accurate than 50 m', north(-10, 80)],
  ])('when %s, shows the route feet and moves on only by Next', async (_, fix) => {
    const user = userEvent.setup()
    shared = fix
    await start(user)
    await turnShown('Right', '379 ft')
    await nextFocused()
    await send(fix)
    await turnShown('Right', '379 ft')
    await user.keyboard('{Enter}')
    await turnShown('Train to Concourse B, about 3 min', '115 ft')
  })

  it('Next still moves on with a position shared, and the countdown carries on from the turn chosen', async () => {
    const user = userEvent.setup()
    shared = north(-100)
    await start(user)
    await turnShown('Right', '328 ft')
    await nextFocused()
    await user.keyboard('{Enter}')
    await turnShown('Train to Concourse B, about 3 min', '693 ft')
    await send(north(50))
    await turnShown('Train to Concourse B, about 3 min', '201 ft')
  })

  it('with TURN_BY_LOCATION off, a shared position changes nothing', async () => {
    turnByLocation = false
    const user = userEvent.setup()
    shared = north(-10)
    await start(user)
    await turnShown('Right', '379 ft')
    await send(north(-5))
    await turnShown('Right', '379 ft')
    await user.click(screen.getByRole('button', { name: 'Next' }))
    await turnShown('Train to Concourse B, about 3 min', '115 ft')
  })
})

describe('From where I am', () => {
  // Every request the app makes: its address and headers.
  let sent: string[]

  beforeEach(() => {
    history.replaceState(null, '')
    phoneLocation = true
    startFromHere = true
    sharing = true
    sent = []
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => {
      sent.push([input.method, input.url, JSON.stringify([...input.headers])].join(' '))
      return api(input)
    }))
  })
  afterEach(() => {
    cleanup()
    phoneLocation = false
    startFromHere = false
    sharing = false
    far = false
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  // toGate pairs with the phone on the airport screen, then picks IAD and B41.
  async function toGate() {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
    renderApp()
    await user.click(await screen.findByRole('button', { name: "Use my phone's location" }))
    expect(await screen.findByText('Location from your phone')).toBeTruthy()
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await screen.findByRole('heading', { name: 'Gate B41: from where?' })
    return user
  }

  it('with START_FROM_HERE off, shows only the starting points and never asks where the phone is', async () => {
    startFromHere = false
    await toGate()
    const first = await screen.findByRole('button', { name: east.name })
    await waitFor(() => expect(document.activeElement).toBe(first))
    await vi.advanceTimersByTimeAsync(6_000)
    expect(screen.queryByRole('button', { name: /From where I am/ })).toBeNull()
    expect(sent.some((s) => s.includes('/here'))).toBe(false)
  })

  it('keeps the pairing past the airport screen, and shows From where I am first and focused', async () => {
    await toGate()
    const here = await screen.findByRole('button', { name: /From where I am/ })
    await waitFor(() => expect(document.activeElement).toBe(here))
    expect(here.textContent).toContain('Main Terminal')
    const choices = screen.getAllByRole('listitem').map((li) => li.textContent)
    expect(choices[0]).toContain('From where I am')
    expect(choices[1]).toBe(east.name)
    // One pairing, made on the airport screen and still used on the gate step.
    expect(sent.filter((s) => s.startsWith('POST') && s.includes('/v1/pairings'))).toHaveLength(1)
  })

  it('when the phone stops sharing, shows only the starting points within one poll, the first focused', async () => {
    await toGate()
    await screen.findByRole('button', { name: /From where I am/ })
    sharing = false
    await vi.advanceTimersByTimeAsync(5_000)
    await waitFor(() => expect(screen.queryByRole('button', { name: /From where I am/ })).toBeNull())
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: east.name })))
  })

  it('shows nothing new when the phone is far from every walkway', async () => {
    far = true
    await toGate()
    await screen.findByRole('button', { name: east.name })
    await vi.advanceTimersByTimeAsync(6_000)
    expect(sent.some((s) => s.includes('/v1/airports/IAD/here'))).toBe(true)
    expect(screen.queryByRole('button', { name: /From where I am/ })).toBeNull()
  })

  it('Enter starts directions from where you are, sending the token in a header and no position', async () => {
    const user = await toGate()
    const here = await screen.findByRole('button', { name: /From where I am/ })
    await waitFor(() => expect(document.activeElement).toBe(here))
    await user.keyboard('{Enter}')
    expect(await screen.findByRole('heading', { name: 'From where you are to Gate B41' })).toBeTruthy()
    expect(await screen.findByText('Walk 183 ft (56 m) to AeroTrain, Main Terminal station')).toBeTruthy()
    expect(screen.getByText(/From where you are, on an estimated map\./)).toBeTruthy()
    const routes = sent.filter((s) => s.includes('/route'))
    expect(routes).toHaveLength(1)
    expect(routes[0]).toContain('from=here')
    expect(routes[0]).toContain(`"x-pairing-token","${token}"`)
    for (const s of sent) {
      const address = s.split(' ')[1]
      expect(address).not.toContain('lat')
      expect(address).not.toContain(token)
    }
  })
})

describe('Trip card', () => {
  // Every request the app makes: its address, headers and body.
  let sent: string[]

  beforeEach(() => {
    history.replaceState(null, '')
    clearTrip()
    tripCard = true
    sent = []
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => {
      sent.push([input.method, input.url, JSON.stringify([...input.headers]), await input.clone().text()].join(' '))
      return api(input)
    }))
    vi.useFakeTimers({ toFake: ['Date'] })
    vi.setSystemTime(new Date(2026, 11, 29, 12, 25))
  })
  afterEach(() => {
    cleanup()
    clearTrip()
    tripCard = false
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  async function toGate(user: ReturnType<typeof userEvent.setup>) {
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await screen.findByRole('heading', { name: 'Gate B41: from where?' })
    const first = await screen.findByRole('button', { name: east.name })
    await waitFor(() => expect(document.activeElement).toBe(first))
  }

  // openTrip loads the app on the trip card, as a reload there does, once its first field has focus.
  async function openTrip() {
    history.replaceState({ screen: 'trip' }, '')
    renderApp()
    const departs = await screen.findByLabelText('Departs')
    await waitFor(() => expect(document.activeElement).toBe(departs))
  }

  it('with TRIP_CARD off, shows no Trip button and no boarding line', async () => {
    tripCard = false
    saveTrip({ departure: '14:30', code: 'AB12CD', flight: '' })
    const user = userEvent.setup()
    renderApp()
    await toGate(user)
    await waitFor(() => expect(sent.some((s) => s.includes('/v1/features'))).toBe(true))
    expect(screen.queryByRole('button', { name: 'Trip' })).toBeNull()
    await user.click(screen.getByRole('button', { name: east.name }))
    await screen.findByText('about 6 min')
    expect(screen.queryByText('Boarding')).toBeNull()
  })

  it('shows check-in and boarding times with the time left, and the code in large type, by keyboard alone', async () => {
    const user = userEvent.setup()
    const push = vi.spyOn(history, 'pushState')
    renderApp()
    await toGate(user)
    const trip = await screen.findByRole('button', { name: 'Trip' })
    trip.focus()
    await user.keyboard('{Enter}')
    expect(await screen.findByRole('heading', { name: 'Your trip' })).toBeTruthy()
    const departs = screen.getByLabelText('Departs')
    await waitFor(() => expect(document.activeElement).toBe(departs))

    await user.keyboard('14:30')
    await user.tab()
    expect(document.activeElement).toBe(screen.getByLabelText('Flight'))
    await user.tab()
    expect(document.activeElement).toBe(screen.getByLabelText('Code'))
    await user.keyboard('ab12cd{Enter}')

    expect(await screen.findByText('Check-in closes 13:30')).toBeTruthy()
    expect(screen.getByText('in 1 h 5 min')).toBeTruthy()
    expect(screen.getByText('Boarding starts 13:50')).toBeTruthy()
    expect(screen.getByText('in 1 h 25 min')).toBeTruthy()
    const code = screen.getByLabelText('Confirmation code')
    expect(code.textContent).toBe('AB12CD')
    expect(code.className).toContain('text-5xl')
    expect(loadTrip()).toEqual({ departure: '14:30', code: 'AB12CD', flight: '' })

    // Home, gate, trip: one history entry per screen; Back returns to the gate step.
    expect(push).toHaveBeenCalledTimes(2)
    push.mockRestore()
    screen.getByRole('button', { name: 'Back' }).focus()
    await user.keyboard('{Enter}')
    expect(await screen.findByRole('heading', { name: 'Gate B41: from where?' })).toBeTruthy()
  })

  it('says closed and started once those times have passed', async () => {
    vi.setSystemTime(new Date(2026, 11, 29, 14, 0))
    saveTrip({ departure: '14:30', code: '', flight: '' })
    await openTrip()
    expect(await screen.findByText('closed')).toBeTruthy()
    expect(screen.getByText('started')).toBeTruthy()
  })

  it('refuses a code that is not 6 letters or digits, and saves nothing', async () => {
    const user = userEvent.setup()
    await openTrip()
    await user.type(screen.getByLabelText('Code'), 'ab12c{Enter}')
    expect((await screen.findByRole('alert')).textContent).toContain('6 letters or digits')
    expect(loadTrip()).toBeNull()
    expect(screen.queryByLabelText('Confirmation code')).toBeNull()
  })

  it('keeps the trip after a reload, and Clear trip removes it for good', async () => {
    const user = userEvent.setup()
    await openTrip()
    await user.type(screen.getByLabelText('Departs'), '14:30')
    await user.type(screen.getByLabelText('Code'), 'ab12cd{Enter}')
    await screen.findByLabelText('Confirmation code')

    cleanup()
    await openTrip()
    expect((await screen.findByLabelText('Confirmation code')).textContent).toBe('AB12CD')
    expect(screen.getByText('Check-in closes 13:30')).toBeTruthy()

    screen.getByRole('button', { name: 'Clear trip' }).focus()
    await user.keyboard('{Enter}')
    await waitFor(() => expect(screen.queryByLabelText('Confirmation code')).toBeNull())
    cleanup()
    await openTrip()
    expect(screen.queryByLabelText('Confirmation code')).toBeNull()
    expect(screen.queryByText(/Check-in closes/)).toBeNull()
    expect(localStorage.getItem('travelGoggles.trip')).toBeNull()
  })

  it.each([
    [new Date(2026, 11, 29, 13, 30), 'You reach the gate about 14 min before boarding'],
    [new Date(2026, 11, 29, 13, 45), 'Boarding starts before you arrive'],
  ])('at %s the directions say: %s, and no request carries the trip', async (now, verdict) => {
    vi.setSystemTime(now)
    saveTrip({ departure: '14:30', code: 'AB12CD', flight: '' })
    const user = userEvent.setup()
    renderApp()
    await toGate(user)
    await user.click(screen.getByRole('button', { name: 'Trip' }))
    expect(await screen.findByLabelText('Confirmation code')).toBeTruthy()
    await user.click(screen.getByRole('button', { name: 'Back' }))
    await user.click(await screen.findByRole('button', { name: east.name }))
    expect(await screen.findByText(verdict)).toBeTruthy()

    expect(sent.length).toBeGreaterThan(0)
    for (const s of sent) {
      expect(s.toUpperCase()).not.toContain('AB12CD')
      expect(s).not.toContain('14:30')
      expect(s).not.toContain('14%3A30')
    }
  })

  it('shows no boarding line without a departure, and — when the route time is unknown', async () => {
    const user = userEvent.setup()
    renderApp()
    await toGate(user)
    await user.click(screen.getByRole('button', { name: east.name }))
    await screen.findByText('about 6 min')
    expect(screen.queryByText('Boarding')).toBeNull()

    cleanup()
    history.replaceState(null, '')
    saveTrip({ departure: '14:30', code: '', flight: '' })
    vi.stubGlobal('fetch', vi.fn(async (input: Request) =>
      new URL(input.url).pathname.endsWith('/route') ? json(422, { status: 422, detail: 'no walking route' }) : api(input)))
    renderApp()
    await toGate(user)
    await user.click(screen.getByRole('button', { name: east.name }))
    await screen.findByRole('alert')
    expect(screen.getByText('Boarding')).toBeTruthy()
    expect(screen.getAllByText('—')).toHaveLength(3)
  })
})

describe('Waiting view', () => {
  beforeEach(() => {
    history.replaceState(null, '')
    clearTrip()
    waitingView = walkingView = tripCard = true
    shared = null
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => api(input)))
  })
  afterEach(() => {
    cleanup()
    clearTrip()
    waitingView = walkingView = tripCard = phoneLocation = turnByLocation = false
    shared = null
    vi.unstubAllGlobals()
  })

  const waiting = () => screen.queryByRole('button', { name: 'Waiting' })
  const lines = () => [screen.getByTestId('waiting-gate').textContent, screen.getByTestId('waiting-boarding').textContent]
  // shown waits for the waiting view, then checks it holds the two lines and nothing else.
  async function shown(want: string[]) {
    expect(await screen.findByRole('heading', { name: 'Waiting' })).toBeTruthy()
    expect(lines()).toEqual(want)
    expect(screen.getAllByRole('button')).toHaveLength(1)
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Back' })))
  }
  const press = async (user: ReturnType<typeof userEvent.setup>) => {
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Back' })))
    await user.keyboard('{Enter}')
  }

  // Each screen with a Waiting button while the flag is on, reached by its own path, and its heading.
  const screens: [string, (user: ReturnType<typeof userEvent.setup>) => Promise<void>, string][] = [
    ['airport', async () => {
      renderApp()
      await screen.findByRole('button', { name: /IAD/ })
    }, 'Choose airport'],
    ['gate', async (user) => {
      renderApp()
      await user.click(await screen.findByRole('button', { name: /IAD/ }))
      await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
      await screen.findByRole('button', { name: east.name })
    }, 'Gate B41: from where?'],
    ['trip', async (user) => {
      renderApp()
      await user.click(await screen.findByRole('button', { name: /IAD/ }))
      await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
      await user.click(await screen.findByRole('button', { name: 'Trip' }))
      await screen.findByLabelText('Departs')
    }, 'Your trip'],
    ['directions', async (user) => {
      renderApp()
      await user.click(await screen.findByRole('button', { name: /IAD/ }))
      await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
      await user.click(await screen.findByRole('button', { name: east.name }))
      await screen.findByTestId('turn')
      await user.click(screen.getByRole('button', { name: 'Map' }))
      await screen.findByText('about 6 min')
    }, 'To Gate B41'],
  ]

  it.each(screens)('with WAITING_VIEW off, the %s screen shows no Waiting button', async (_, reach) => {
    waitingView = false
    await reach(userEvent.setup())
    await waitFor(() => expect(vi.mocked(fetch).mock.calls.length).toBeGreaterThan(0))
    expect(waiting()).toBeNull()
  })

  it('with WAITING_VIEW off, the walking view shows no Waiting button and the trip card no Gate field', async () => {
    waitingView = false
    const user = userEvent.setup()
    await screens[3][1](user)
    await user.click(screen.getByRole('button', { name: 'Walk' }))
    await screen.findByTestId('turn')
    expect(waiting()).toBeNull()
    cleanup()
    history.replaceState(null, '')
    await screens[2][1](user)
    expect(screen.queryByLabelText('Gate')).toBeNull()
  })

  it.each(screens)('Waiting on the %s screen shows the two lines, and one press returns there', async (_, reach, heading) => {
    const user = userEvent.setup()
    const before = history.length
    await reach(user)
    const entries = history.length
    await user.click((await screen.findByRole('button', { name: 'Waiting' })))
    // Before a gate is chosen, with an empty trip card, both lines are unknown.
    await shown([heading === 'Choose airport' ? 'Gate —' : 'Gate B41', 'Boarding starts —'])
    // One entry at most: on the map, it takes the place of the walking view left ahead of it.
    expect(history.length).toBeLessThanOrEqual(entries + 1)
    expect(history.length - before + 1).toBeLessThanOrEqual(5)
    await press(user)
    expect(await screen.findByRole('heading', { name: heading })).toBeTruthy()
  })

  it('shows the gate on the gate step before one is chosen too', async () => {
    renderApp()
    await userEvent.setup().click(await screen.findByRole('button', { name: /IAD/ }))
    await screen.findByLabelText('Your gate')
    expect(await screen.findByRole('button', { name: 'Waiting' })).toBeTruthy()
  })

  it('from walking, shows the chosen gate and the card\'s boarding time, and one press lands on the map', async () => {
    saveTrip({ departure: '14:30', code: '', flight: '' })
    const user = userEvent.setup()
    const before = history.length
    renderApp()
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await user.click(await screen.findByRole('button', { name: east.name }))
    await screen.findByTestId('turn')
    await user.click(screen.getByRole('button', { name: 'Waiting' }))
    await shown(['Gate B41', 'Boarding starts 13:50'])
    // Home, gate, directions, waiting in walking's place: four entries, within the host's five.
    expect(history.length - before).toBe(3)
    await press(user)
    expect(await screen.findByRole('heading', { name: 'To Gate B41' })).toBeTruthy()
  })

  it('shows the gate saved on the trip card over the chosen one', async () => {
    const user = userEvent.setup()
    await screens[2][1](user)
    await user.type(screen.getByLabelText('Departs'), '9:05')
    await user.type(screen.getByLabelText('Gate'), 'c3{Enter}')
    await waitFor(() => expect(loadTrip()).toEqual({ departure: '09:05', code: '', flight: '', gate: 'C3' }))
    await user.click(screen.getByRole('button', { name: 'Waiting' }))
    await shown(['Gate C3', 'Boarding starts 08:25'])
  })

  it('refuses a gate longer than 4 letters or digits on the trip card', async () => {
    const user = userEvent.setup()
    await screens[2][1](user)
    await user.type(screen.getByLabelText('Gate'), 'B1411{Enter}')
    expect((await screen.findByRole('alert')).textContent).toContain('4 letters or digits')
    expect(loadTrip()).toBeNull()
  })

  it('with TRIP_CARD off, shows the chosen gate and — for boarding', async () => {
    tripCard = false
    saveTrip({ departure: '14:30', code: '', flight: '', gate: 'C3' })
    const user = userEvent.setup()
    await screens[3][1](user)
    await user.click(screen.getByRole('button', { name: 'Waiting' }))
    await shown(['Gate B41', 'Boarding starts —'])
  })

  describe('on arrival', () => {
    beforeEach(() => {
      phoneLocation = turnByLocation = true
    })

    async function walk(user: ReturnType<typeof userEvent.setup>) {
      renderApp()
      await user.click(await screen.findByRole('button', { name: "Use my phone's location" }))
      await screen.findByRole('region', { name: 'Phone location' })
      await user.click(await screen.findByRole('button', { name: /IAD/ }))
      await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
      await user.click(await screen.findByRole('button', { name: east.name }))
      await waitFor(() => expect(screen.getByTestId('turn').textContent).toBe(train))
    }
    // Starting 10 m short of the first turn, the walk is on to the train.
    const train = 'Train to Concourse B, about 3 min'
    const send = async (fix: typeof shared) => {
      shared = fix
      await queries.refetchQueries({ queryKey: ['phone-position'] })
    }

    it('opens by itself within 15 m of the gate, once per walk, and one press lands on the map', async () => {
      const user = userEvent.setup()
      const before = history.length
      shared = north(-10)
      await walk(user)
      // 16 m short of the gate: on the last turn, not yet arrived.
      await send(north(711.6 - 16))
      await waitFor(() => expect(screen.getByTestId('turn').textContent).toBe('Gate B41'))
      expect(screen.queryByRole('heading', { name: 'Waiting' })).toBeNull()
      await send(north(711.6 - 14))
      await shown(['Gate B41', 'Boarding starts —'])
      expect(history.length - before).toBe(3)

      await press(user)
      expect(await screen.findByRole('heading', { name: 'To Gate B41' })).toBeTruthy()
      // Walk again at the gate: the walking view stays.
      await user.click(screen.getByRole('button', { name: 'Walk' }))
      await waitFor(() => expect(screen.getByTestId('turn').textContent).toBe('Gate B41'))
      await send(north(711.6))
      expect(screen.queryByRole('heading', { name: 'Waiting' })).toBeNull()
      expect(screen.getByTestId('turn').textContent).toBe('Gate B41')

      // A new route opens it again on arrival.
      history.back()
      await screen.findByRole('heading', { name: 'To Gate B41' })
      history.back()
      await screen.findByRole('heading', { name: 'Gate B41: from where?' })
      await send(north(-10))
      await user.click(await screen.findByRole('button', { name: east.name }))
      await waitFor(() => expect(screen.getByTestId('turn').textContent).toBe(train))
      await send(north(711.6))
      await shown(['Gate B41', 'Boarding starts —'])
    })

    it('with WAITING_VIEW off, arriving opens nothing', async () => {
      waitingView = false
      const user = userEvent.setup()
      shared = north(-10)
      await walk(user)
      await send(north(711.6))
      await waitFor(() => expect(screen.getByTestId('turn').textContent).toBe('Gate B41'))
      expect(screen.queryByRole('heading', { name: 'Waiting' })).toBeNull()
    })
  })
})

describe('DFW', () => {
  // DFW as the Go service answers it with DFW_DIRECTIONS on: its checkpoints, Skylink stations and the A → D20 route.
  const terminals = ['A', 'B', 'C', 'D', 'E']
  const starts = [
    ...terminals.map((t) => ({ id: `sec-${t.toLowerCase()}`, name: `Terminal ${t} security`, kind: 'checkpoint', area: `Terminal ${t}`, at: [0, 0] })),
    ...terminals.flatMap((t) => ['north', 'south'].map((s) => ({
      id: `st-${t.toLowerCase()}-${s[0]}`, name: `Skylink, Terminal ${t} ${s}`, kind: 'station', area: `Terminal ${t}`, at: [0, 0],
    }))),
  ]
  const d20 = { id: 'gate-d20', name: 'Gate D20', kind: 'gate', area: 'Terminal D', at: [-450.9, 69.9] }
  const route = {
    from: 'Terminal A security', to: 'Gate D20', walkMetres: 571.1, walkFeet: 1873.6, walkMinutes: 8, trainMinutes: 6, minutes: 14,
    legs: [
      { train: false, metres: 353.4, path: [[420, 900], [480, 900], [383, 1133], [412, 1162]], step: 'Walk 1,159 ft (353 m) to Skylink, Terminal A north' },
      { train: true, metres: 1724, rideMinutes: 6, path: [[412, 1162], [-412, 1162], [-412, 638], [-412, 262]], step: 'Take the Skylink to Terminal D (about 6 min)' },
      { train: false, metres: 217.7, path: [[-412, 262], [-383, 233], [-450.9, 69.9]], step: 'Walk 714 ft (218 m) to Gate D20' },
    ],
    turns: [
      { direction: 'left', metres: 60, feet: 196.9, step: 'Turn left' },
      { direction: 'right', metres: 252.4, feet: 828, step: 'Turn right' },
      { direction: 'train', metres: 41, feet: 134.6, rideMinutes: 6, step: 'Train to Terminal D, about 6 min' },
      { direction: 'right', metres: 41, feet: 134.6, step: 'Turn right' },
      { direction: 'arrive', metres: 176.7, feet: 579.6, step: 'Gate D20' },
    ],
  }
  function dfw(req: Request): Response {
    switch (new URL(req.url).pathname) {
      case '/v1/airports':
        return json(200, { items: [
          { code: 'DFW', name: 'Dallas/Fort Worth International', city: 'Dallas/Fort Worth, Texas' },
          { code: 'IAD', name: 'Washington Dulles International', city: 'Dulles, Virginia' },
        ] })
      case '/v1/airports/DFW':
        return json(200, {
          code: 'DFW', name: 'Dallas/Fort Worth International', city: '', source: '', trainSource: '', mapSource: 'schematic',
          outlines: [{ name: 'Terminal A', points: [[150, 1250], [500, 900], [150, 550]] }], places: [...starts, d20],
        })
      case '/v1/airports/DFW/gates/D20':
        return json(200, d20)
      case '/v1/airports/DFW/gates/D99':
        return json(404, { status: 404, title: 'Not Found', detail: 'gate D99 is not known at DFW', suggestions: ['D39', 'D29', 'D19'] })
      case '/v1/airports/DFW/route':
        return json(200, route)
    }
    return api(req)
  }

  beforeEach(() => {
    history.replaceState(null, '')
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => dfw(input)))
  })
  afterEach(() => {
    cleanup()
    walkingView = false
    vi.unstubAllGlobals()
  })

  async function toGate(user: ReturnType<typeof userEvent.setup>) {
    renderApp()
    await user.click(await screen.findByRole('button', { name: /DFW/ }))
    expect(await screen.findByRole('heading', { name: 'DFW: your gate' })).toBeTruthy()
    const gate = await screen.findByLabelText('Your gate')
    await user.type(gate, 'D99{Enter}')
    expect((await screen.findByRole('alert')).textContent).toContain("Gate D99 isn't known at DFW")
    expect(screen.getByRole('button', { name: 'D39' })).toBeTruthy()
    await user.clear(gate)
    await user.type(gate, 'D20{Enter}')
    expect(await screen.findByRole('heading', { name: 'Gate D20: from where?' })).toBeTruthy()
  }

  it('lists DFW, suggests DFW gates for D99, and offers every checkpoint and Skylink station as a button, the first focused', async () => {
    const user = userEvent.setup()
    renderApp()
    expect(await screen.findByRole('button', { name: /Dallas\/Fort Worth International/ })).toBeTruthy()
    cleanup()
    await toGate(user)
    for (const s of starts) expect(screen.getByRole('button', { name: s.name })).toBeTruthy()
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Terminal A security' })))
  })

  it('from Terminal A security to D20, shows the route, distance, time and the Skylink step', async () => {
    const user = userEvent.setup()
    await toGate(user)
    await user.click(screen.getByRole('button', { name: 'Terminal A security' }))
    expect(await screen.findByText('Take the Skylink to Terminal D (about 6 min)')).toBeTruthy()
    expect(screen.getByText('1,874 ft (571 m)')).toBeTruthy()
    expect(screen.getByText('about 14 min')).toBeTruthy()
    expect(screen.getAllByTestId('route-line')).toHaveLength(3)
  })

  it('in the walking view, the train turn reads Train to Terminal D', async () => {
    walkingView = true
    const user = userEvent.setup()
    await toGate(user)
    await user.click(screen.getByRole('button', { name: 'Terminal A security' }))
    await waitFor(() => expect(screen.getByTestId('turn').textContent).toBe('Left'))
    await user.click(screen.getByRole('button', { name: 'Next' }))
    await user.click(screen.getByRole('button', { name: 'Next' }))
    await waitFor(() => expect(screen.getByTestId('turn').textContent).toBe('Train to Terminal D, about 6 min'))
  })
})

describe('Boarding view', () => {
  // Every request the app makes: its address, headers and body.
  let sent: string[]

  beforeEach(() => {
    history.replaceState(null, '')
    clearTrip()
    boardingView = tripCard = waitingView = walkingView = true
    sent = []
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => {
      sent.push([input.method, input.url, JSON.stringify([...input.headers]), await input.clone().text()].join(' '))
      return api(input)
    }))
    // Boarding for a 13:10 departure starts at 12:30, five minutes on.
    vi.useFakeTimers({ shouldAdvanceTime: true })
    vi.setSystemTime(new Date(2026, 11, 29, 12, 25))
  })
  afterEach(() => {
    cleanup()
    clearTrip()
    boardingView = tripCard = waitingView = walkingView = cabinOverview = false
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  const setup = () => userEvent.setup({ advanceTimers: vi.advanceTimersByTime })
  const minutes = (n: number) =>
    act(() => {
      vi.advanceTimersByTime(n * 60_000)
    })
  const text = (id: string) => screen.queryByTestId(id)?.textContent ?? null
  const lines = () => ['boarding-gate', 'boarding-flight', 'boarding-seat', 'boarding-group'].map(text)
  const press = async (user: ReturnType<typeof setup>) => {
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Back' })))
    await user.keyboard('{Enter}')
  }
  async function openTrip() {
    history.replaceState({ screen: 'trip' }, '')
    renderApp()
    const departs = await screen.findByLabelText('Departs')
    await waitFor(() => expect(document.activeElement).toBe(departs))
  }

  it.each([
    ['BOARDING_VIEW', () => (boardingView = false)],
    ['TRIP_CARD', () => (tripCard = false)],
  ])('with %s off, the trip card has no Seat or Group and boarding opens nothing', async (_, off) => {
    off()
    saveTrip({ departure: '13:10', code: '', flight: 'UA 924', gate: 'B41', seat: '23A', group: '3' })
    if (tripCard) await openTrip()
    else {
      renderApp()
      await screen.findByRole('button', { name: /IAD/ })
    }
    await waitFor(() => expect(sent.some((s) => s.includes('/v1/features'))).toBe(true))
    expect(screen.queryByLabelText('Seat')).toBeNull()
    expect(screen.queryByLabelText('Group')).toBeNull()
    await minutes(10)
    expect(screen.queryByRole('heading', { name: 'Boarding' })).toBeNull()
  })

  it('keeps the seat and group on the glasses, refuses a malformed one, and Clear trip clears them', async () => {
    const user = setup()
    await openTrip()
    await user.type(screen.getByLabelText('Departs'), '14:30')
    await user.type(screen.getByLabelText('Seat'), 'A23{Enter}')
    expect((await screen.findByRole('alert')).textContent).toBe('The seat is a row of up to 3 digits and a letter, such as 23A.')
    expect(loadTrip()).toBeNull()
    await user.clear(screen.getByLabelText('Seat'))
    await user.type(screen.getByLabelText('Seat'), '23a')
    await user.type(screen.getByLabelText('Group'), 'zone-2{Enter}')
    expect((await screen.findByRole('alert')).textContent).toBe('The group is up to 8 letters, digits and spaces, such as 3 or Zone 2.')
    await user.clear(screen.getByLabelText('Group'))
    await user.type(screen.getByLabelText('Group'), 'zone 2{Enter}')
    await waitFor(() => expect(loadTrip()).toEqual({ departure: '14:30', code: '', flight: '', seat: '23A', group: 'ZONE 2' }))
    expect(screen.queryByRole('alert')).toBeNull()

    // A reload keeps them.
    cleanup()
    await openTrip()
    expect((screen.getByLabelText('Seat') as HTMLInputElement).value).toBe('23A')
    expect((screen.getByLabelText('Group') as HTMLInputElement).value).toBe('ZONE 2')

    // Every control is reachable from the keyboard, Seat and Group on one row after Gate.
    screen.getByLabelText('Gate').focus()
    await user.tab()
    expect(document.activeElement).toBe(screen.getByLabelText('Seat'))
    await user.tab()
    expect(document.activeElement).toBe(screen.getByLabelText('Group'))
    await user.tab()
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Save' }))

    await user.click(screen.getByRole('button', { name: 'Clear trip' }))
    expect(loadTrip()).toBeNull()
    expect((screen.getByLabelText('Seat') as HTMLInputElement).value).toBe('')
    expect((screen.getByLabelText('Group') as HTMLInputElement).value).toBe('')

    // Nothing the page sent carries the seat or group, nor any of the trip.
    expect(sent.length).toBeGreaterThan(0)
    for (const s of sent) expect(s).not.toMatch(/23A|ZONE|14:30/i)
  })

  it.each([
    [true, ['23', 'C']],
    [false, null],
  ])('with CABIN_OVERVIEW %s and seat 23C, the boarding view that opens by itself marks %j', async (on, want) => {
    cabinOverview = on
    saveTrip({ departure: '13:10', code: '', flight: 'UA 924', gate: 'B41', seat: '23C', group: '3' })
    renderApp()
    await screen.findByRole('button', { name: /IAD/ })
    await waitFor(() => expect(sent.some((s) => s.includes('/v1/features'))).toBe(true))
    await minutes(5)
    expect(await screen.findByRole('heading', { name: 'Boarding' })).toBeTruthy()
    expect(lines()).toEqual(['Gate B41', 'UA 924', 'Seat23C', 'Group3'])
    const marked = screen.queryAllByTestId('cabin-seat')
    expect(marked.length ? [marked[0].getAttribute('data-row'), marked[0].getAttribute('data-letter')] : null).toEqual(want)
    expect(marked.length).toBe(on ? 1 : 0)
    expect(text('cabin-caption')).toBe(on ? 'Row 23 · Seat C' : null)
    expect(screen.getAllByRole('button')).toHaveLength(1)
    for (const s of sent) expect(s).not.toMatch(/23C/i)
  })

  it('opens by itself when boarding starts, with the seat and group large, once per departure', async () => {
    saveTrip({ departure: '13:10', code: '', flight: 'UA 924', gate: 'B41', seat: '23A', group: '3' })
    const user = setup()
    renderApp()
    await screen.findByRole('button', { name: /IAD/ })
    await waitFor(() => expect(sent.some((s) => s.includes('/v1/features'))).toBe(true))
    await minutes(4)
    expect(screen.queryByRole('heading', { name: 'Boarding' })).toBeNull()
    const push = vi.spyOn(history, 'pushState')
    await minutes(1)
    expect(await screen.findByRole('heading', { name: 'Boarding' })).toBeTruthy()
    // Over any other screen it adds one entry.
    expect(push).toHaveBeenCalledTimes(1)
    push.mockRestore()
    expect(lines()).toEqual(['Gate B41', 'UA 924', 'Seat23A', 'Group3'])
    expect(screen.getByText('23A').className).toContain('text-7xl')
    expect(screen.getAllByRole('button')).toHaveLength(1)

    await press(user)
    expect(await screen.findByRole('heading', { name: 'Choose airport' })).toBeTruthy()
    await minutes(5)
    expect(screen.queryByRole('heading', { name: 'Boarding' })).toBeNull()
    for (const s of sent) expect(s).not.toMatch(/23A|13:10/)
  })

  it('shows only the gate and flight without a seat or group, when boarding has already started on opening', async () => {
    vi.setSystemTime(new Date(2026, 11, 29, 12, 45))
    saveTrip({ departure: '13:10', code: '', flight: '' })
    renderApp()
    expect(await screen.findByRole('heading', { name: 'Boarding' })).toBeTruthy()
    expect(lines()).toEqual(['Gate —', '—', null, null])
    expect(screen.queryByText('Seat')).toBeNull()
    expect(screen.queryByText('Group')).toBeNull()
  })

  it('on a reload at the boarding view, stays there and adds no history entry', async () => {
    vi.setSystemTime(new Date(2026, 11, 29, 12, 45))
    saveTrip({ departure: '13:10', code: '', flight: 'UA 924', seat: '23A', group: '3' })
    history.replaceState({ screen: 'boarding' }, '')
    const push = vi.spyOn(history, 'pushState')
    const replace = vi.spyOn(history, 'replaceState')
    renderApp()
    expect(await screen.findByRole('heading', { name: 'Boarding' })).toBeTruthy()
    await minutes(1)
    expect(lines()).toEqual(['Gate —', 'UA 924', 'Seat23A', 'Group3'])
    expect(push).not.toHaveBeenCalled()
    expect(replace).not.toHaveBeenCalled()
    push.mockRestore()
    replace.mockRestore()
  })

  it('opens nothing for a departure already gone', async () => {
    vi.setSystemTime(new Date(2026, 11, 29, 13, 15))
    saveTrip({ departure: '13:10', code: '', flight: 'UA 924' })
    renderApp()
    await screen.findByRole('button', { name: /IAD/ })
    await waitFor(() => expect(sent.some((s) => s.includes('/v1/features'))).toBe(true))
    await minutes(1)
    expect(screen.queryByRole('heading', { name: 'Boarding' })).toBeNull()
  })

  it.each(['walking', 'waiting'])('from %s, takes its entry, and one press lands on the map', async (over) => {
    saveTrip({ departure: '13:10', code: '', flight: 'UA 924', seat: '23A', group: '3' })
    const user = setup()
    renderApp()
    await user.click(await screen.findByRole('button', { name: /IAD/ }))
    await user.type(await screen.findByLabelText('Your gate'), 'B41{Enter}')
    await user.click(await screen.findByRole('button', { name: east.name }))
    await screen.findByTestId('turn')
    if (over === 'waiting') {
      await user.click(screen.getByRole('button', { name: 'Waiting' }))
      await screen.findByRole('heading', { name: 'Waiting' })
    }
    const push = vi.spyOn(history, 'pushState')
    const replace = vi.spyOn(history, 'replaceState')
    await minutes(5)
    expect(await screen.findByRole('heading', { name: 'Boarding' })).toBeTruthy()
    // The chosen gate shows when the trip card has none.
    expect(lines()).toEqual(['Gate B41', 'UA 924', 'Seat23A', 'Group3'])
    // It takes the entry it opened over and adds none.
    expect(push).not.toHaveBeenCalled()
    expect(replace).toHaveBeenCalledTimes(1)
    expect(replace).toHaveBeenCalledWith({ screen: 'boarding' }, '')
    push.mockRestore()
    replace.mockRestore()
    await press(user)
    expect(await screen.findByRole('heading', { name: 'To Gate B41' })).toBeTruthy()
  })
})

describe('BNE', () => {
  // BNE as the Go service answers it with BNE_DIRECTIONS on: each terminal's checkpoint and Airtrain station, and the
  // International security → Gate 78 and → Gate 5 routes.
  const starts = [
    { id: 'sec-dom', name: 'Domestic Terminal security', kind: 'checkpoint', area: 'Domestic Terminal', at: [60, 1100] },
    { id: 'sec-intl', name: 'International Terminal security', kind: 'checkpoint', area: 'International Terminal', at: [130, -1100] },
    { id: 'st-dom', name: 'Airtrain, Domestic Terminal', kind: 'station', area: 'Domestic Terminal', at: [260, 1100] },
    { id: 'st-intl', name: 'Airtrain, International Terminal', kind: 'station', area: 'International Terminal', at: [330, -1100] },
  ]
  const g78 = { id: 'gate-78', name: 'Gate 78', kind: 'gate', area: 'International Terminal', at: [-133.3, -1011.1] }
  const g5 = { id: 'gate-5', name: 'Gate 5', kind: 'gate', area: 'Domestic Terminal', at: [-200, 1216.7] }
  const toG78 = {
    from: 'International Terminal security', to: 'Gate 78', walkMetres: 284.8, walkFeet: 934.4, walkMinutes: 4, trainMinutes: 0, minutes: 4,
    legs: [
      { train: false, metres: 284.8, path: [[130, -1100], [40, -1100], [-133.3, -1011.1]], step: 'Walk 934 ft (285 m) through International Terminal security to Gate 78' },
    ],
    turns: [{ direction: 'arrive', metres: 284.8, feet: 934.4, step: 'Gate 78' }],
  }
  const toG5 = {
    from: 'International Terminal security', to: 'Gate 5', walkMetres: 713.7, walkFeet: 2341.4, walkMinutes: 10, trainMinutes: 10, minutes: 20,
    legs: [
      { train: false, metres: 200, path: [[130, -1100], [330, -1100]], step: 'Walk 656 ft (200 m) to Airtrain, International Terminal' },
      { train: true, metres: 2201.1, rideMinutes: 10, path: [[330, -1100], [260, 1100]], step: 'Take the Airtrain to Domestic Terminal (about 10 min)' },
      { train: false, metres: 513.7, path: [[260, 1100], [60, 1100], [-100, 1100], [-200, 1216.7]], step: 'Walk 1,685 ft (514 m) through Domestic Terminal security to Gate 5' },
    ],
    turns: [
      { direction: 'train', metres: 200, feet: 656.2, rideMinutes: 10, step: 'Train to Domestic Terminal, about 10 min' },
      { direction: 'right', metres: 360, feet: 1181.1, step: 'Turn right' },
      { direction: 'arrive', metres: 153.7, feet: 504.1, step: 'Gate 5' },
    ],
  }
  function bne(req: Request): Response {
    const url = new URL(req.url)
    switch (url.pathname) {
      case '/v1/airports':
        return json(200, { items: [
          { code: 'BNE', name: 'Brisbane', city: 'Brisbane, Queensland' },
          { code: 'IAD', name: 'Washington Dulles International', city: 'Dulles, Virginia' },
        ] })
      case '/v1/airports/BNE':
        return json(200, {
          code: 'BNE', name: 'Brisbane', city: '', source: '', trainSource: '',
          ...(fromOSM
            ? { mapSource: 'openstreetmap', mapCredit: '© OpenStreetMap contributors', mapGates: [[-133, -1011]] }
            : { mapSource: 'schematic' }),
          outlines: [{ name: 'International Terminal', points: [[-380, -870], [180, -1040], [-380, -1330]] }], places: [...starts, g5, g78],
        })
      case '/v1/airports/BNE/gates/78':
        return json(200, g78)
      case '/v1/airports/BNE/gates/5':
        return json(200, g5)
      case '/v1/airports/BNE/gates/99':
        return json(404, { status: 404, title: 'Not Found', detail: 'gate 99 is not known at BNE', suggestions: ['91', '90', '89'] })
      case '/v1/airports/BNE/route':
        return json(200, url.searchParams.get('to') === 'gate-5' ? toG5 : toG78)
    }
    return api(req)
  }

  beforeEach(() => {
    history.replaceState(null, '')
    vi.stubGlobal('fetch', vi.fn(async (input: Request) => bne(input)))
  })
  afterEach(() => {
    cleanup()
    openMap = false
    fromOSM = false
    openMapRoute = false
    vi.unstubAllGlobals()
  })

  async function toGate(user: ReturnType<typeof userEvent.setup>, name: string) {
    renderApp()
    await user.click(await screen.findByRole('button', { name: /BNE/ }))
    expect(await screen.findByRole('heading', { name: 'BNE: your gate' })).toBeTruthy()
    await user.type(await screen.findByLabelText('Your gate'), `${name}{Enter}`)
    expect(await screen.findByRole('heading', { name: `Gate ${name}: from where?` })).toBeTruthy()
  }

  it('lists BNE, and offers each terminal\'s checkpoint and Airtrain station as a button, the first focused', async () => {
    const user = userEvent.setup()
    renderApp()
    expect(await screen.findByRole('button', { name: /Brisbane/ })).toBeTruthy()
    cleanup()
    await toGate(user, '78')
    for (const s of starts) expect(screen.getByRole('button', { name: s.name })).toBeTruthy()
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Domestic Terminal security' })))
  })

  it('suggests BNE gates for one it does not have', async () => {
    const user = userEvent.setup()
    renderApp()
    await user.click(await screen.findByRole('button', { name: /BNE/ }))
    await user.type(await screen.findByLabelText('Your gate'), '99{Enter}')
    expect((await screen.findByRole('alert')).textContent).toContain("Gate 99 isn't known at BNE")
    for (const s of ['91', '90', '89']) expect(screen.getByRole('button', { name: s })).toBeTruthy()
  })

  it('from International Terminal security to Gate 78, shows the map, distance, time and the steps', async () => {
    const user = userEvent.setup()
    await toGate(user, '78')
    await user.click(screen.getByRole('button', { name: 'International Terminal security' }))
    expect(await screen.findByText('Walk 934 ft (285 m) through International Terminal security to Gate 78')).toBeTruthy()
    expect(screen.getByText('On foot')).toBeTruthy()
    expect(screen.getByText('934 ft (285 m)')).toBeTruthy()
    expect(screen.getByText('Time')).toBeTruthy()
    expect(screen.getByText('about 4 min')).toBeTruthy()
    expect(screen.getAllByTestId('route-line')).toHaveLength(1)
    expect(screen.queryByText(/Airtrain/)).toBeNull()
    expect(screen.getByText(/Map is a schematic, not surveyed/)).toBeTruthy()
    expect(screen.queryByText('© OpenStreetMap contributors')).toBeNull()
  })

  it('with OPEN_MAP on and BNE lined up with OpenStreetMap, credits it under the map', async () => {
    openMap = true
    fromOSM = true
    const user = userEvent.setup()
    await toGate(user, '78')
    await user.click(screen.getByRole('button', { name: 'International Terminal security' }))
    expect(await screen.findByText('© OpenStreetMap contributors')).toBeTruthy()
    expect(screen.queryByText(/schematic/)).toBeNull()
  })

  it('from International Terminal security to Gate 5, shows the Airtrain step and security on arrival', async () => {
    const user = userEvent.setup()
    await toGate(user, '5')
    await user.click(screen.getByRole('button', { name: 'International Terminal security' }))
    expect(await screen.findByText('Take the Airtrain to Domestic Terminal (about 10 min)')).toBeTruthy()
    expect(screen.getByText('Walk 1,685 ft (514 m) through Domestic Terminal security to Gate 5')).toBeTruthy()
    expect(screen.getByText('about 20 min')).toBeTruthy()
    expect(screen.getAllByTestId('route-line')).toHaveLength(3)
  })
})
