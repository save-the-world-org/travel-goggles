import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, render, screen } from '@testing-library/preact'
import userEvent from '@testing-library/user-event'
import { PhonePage } from './PhonePage'
import { newClient } from '../api/client'

type Success = (p: { coords: { latitude: number; longitude: number; accuracy: number } }) => void
type Failure = (e: { code: number; PERMISSION_DENIED: number }) => void

let calls: { method: string; path: string; body: string }[] = []
let putStatus = 204
let onSuccess: Success | null = null
let onFailure: Failure | null = null
const clearWatch = vi.fn()

describe('PhonePage', () => {
  beforeEach(() => {
    calls = []
    putStatus = 204
    onSuccess = onFailure = null
    clearWatch.mockReset()
    vi.stubGlobal(
      'fetch',
      vi.fn(async (req: Request) => {
        calls.push({ method: req.method, path: new URL(req.url).pathname, body: await req.text() })
        return new Response(null, { status: req.method === 'PUT' ? putStatus : 204 })
      }),
    )
    Object.defineProperty(navigator, 'geolocation', {
      configurable: true,
      value: {
        watchPosition: vi.fn((ok: Success, fail: Failure) => {
          onSuccess = ok
          onFailure = fail
          return 7
        }),
        clearWatch,
      },
    })
  })
  afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
  })

  const start = async (code = 'k7m3qx') => {
    const user = userEvent.setup()
    render(<PhonePage client={newClient()} />)
    await user.type(screen.getByLabelText('Code from your glasses'), code)
    await user.click(screen.getByRole('button', { name: 'Share my location' }))
    return user
  }

  it('asks for the 6-character code before asking for location', async () => {
    await start('K7M')
    expect(screen.getByRole('alert').textContent).toContain('6-character code')
    expect(navigator.geolocation.watchPosition).not.toHaveBeenCalled()
  })

  it('sends the position for the code, at most every 5 seconds, then stops with DELETE', async () => {
    const user = await start()
    onSuccess!({ coords: { latitude: 38.9531, longitude: -77.4565, accuracy: 12 } })
    onSuccess!({ coords: { latitude: 38.9532, longitude: -77.4566, accuracy: 12 } })
    expect(await screen.findByText('Sharing your location with your glasses.')).toBeTruthy()
    expect(calls).toEqual([
      { method: 'PUT', path: '/v1/pairings/K7M3QX/position', body: '{"lat":38.9531,"lon":-77.4565,"accuracy":12}' },
    ])

    await user.click(screen.getByRole('button', { name: 'Stop sharing' }))
    expect(clearWatch).toHaveBeenCalledWith(7)
    expect(calls[1]).toEqual({ method: 'DELETE', path: '/v1/pairings/K7M3QX/position', body: '' })
    expect(screen.getByRole('status').textContent).toBe('Not sharing your location.')
    expect(screen.getByRole('button', { name: 'Share my location' })).toBeTruthy()
  })

  it('says location is off and how to allow it when the phone denies it', async () => {
    await start()
    onFailure!({ code: 1, PERMISSION_DENIED: 1 })
    const alert = await screen.findByRole('alert')
    expect(alert.textContent).toContain('Location is off')
    expect(alert.textContent).toContain("allow location for this site in your browser's settings")
    expect(calls).toEqual([])
  })

  it('stops and says so when the code is not open', async () => {
    putStatus = 404
    await start()
    onSuccess!({ coords: { latitude: 38.9531, longitude: -77.4565, accuracy: 12 } })
    expect((await screen.findByRole('alert')).textContent).toContain("That code isn't open")
    expect(clearWatch).toHaveBeenCalledWith(7)
  })

  it('keeps nothing on the phone', async () => {
    await start()
    onSuccess!({ coords: { latitude: 38.9531, longitude: -77.4565, accuracy: 12 } })
    await screen.findByText('Sharing your location with your glasses.')
    expect(localStorage.length).toBe(0)
    expect(sessionStorage.length).toBe(0)
  })
})
