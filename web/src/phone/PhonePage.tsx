import { useEffect, useRef, useState } from 'react'
import type { Client } from '../api/client'

// The phone sends its position at most this often, and again at least this often while it stands still, so the
// glasses' copy, which expires 2 minutes after the last one, stays fresh.
export const SEND_MS = 5_000
export const RESEND_MS = 30_000

type Status = { text: string; alert?: boolean }

const idle: Status = { text: 'Not sharing your location.' }

// PhonePage shares the phone's location with the glasses paired by the code they show. The position is sent and
// never kept: nothing is written to the phone's storage.
export function PhonePage({ client }: { client: Client }) {
  const [code, setCode] = useState('')
  const [sharing, setSharing] = useState(false)
  const [status, setStatus] = useState<Status>(idle)
  const watch = useRef<number | null>(null)
  const timer = useRef<ReturnType<typeof setInterval> | null>(null)
  const last = useRef<{ lat: number; lon: number; accuracy: number; sent: number } | null>(null)

  const halt = () => {
    if (watch.current != null) navigator.geolocation.clearWatch(watch.current)
    if (timer.current != null) clearInterval(timer.current)
    watch.current = null
    timer.current = null
    last.current = null
    setSharing(false)
  }
  useEffect(() => halt, [])

  const send = async (c: string, lat: number, lon: number, accuracy: number) => {
    last.current = { lat, lon, accuracy, sent: Date.now() }
    const { response } = await client.PUT('/v1/pairings/{code}/position', {
      params: { path: { code: c } },
      body: { lat, lon, accuracy },
    })
    if (response.status === 404) {
      halt()
      setStatus({ text: "That code isn't open. Check it, or make a new one on your glasses.", alert: true })
    } else if (!response.ok) {
      setStatus({ text: "Couldn't reach your glasses. Still trying.", alert: true })
    } else {
      setStatus({ text: 'Sharing your location with your glasses.' })
    }
  }

  const share = (e: { preventDefault: () => void }) => {
    e.preventDefault()
    const c = code.trim().toUpperCase()
    if (c.length !== 6) {
      setStatus({ text: 'Type the 6-character code your glasses show.', alert: true })
      return
    }
    if (!('geolocation' in navigator)) {
      setStatus({ text: "This browser can't share its location.", alert: true })
      return
    }
    setSharing(true)
    setStatus({ text: 'Finding your location…' })
    // Asked from the tap, as phone browsers require.
    watch.current = navigator.geolocation.watchPosition(
      (p) => {
        const prev = last.current
        if (prev && Date.now() - prev.sent < SEND_MS) return
        void send(c, p.coords.latitude, p.coords.longitude, p.coords.accuracy)
      },
      (err) => {
        halt()
        setStatus(
          err.code === err.PERMISSION_DENIED
            ? {
                text: "Location is off. To share it, allow location for this site in your browser's settings, then tap Share my location again.",
                alert: true,
              }
            : { text: "Couldn't find your location. Try again outside or near a window.", alert: true },
        )
      },
      { enableHighAccuracy: true, maximumAge: 10_000 },
    )
    timer.current = setInterval(() => {
      const prev = last.current
      if (prev && Date.now() - prev.sent >= RESEND_MS) void send(c, prev.lat, prev.lon, prev.accuracy)
    }, RESEND_MS)
  }

  const stop = async () => {
    halt()
    setStatus(idle)
    await client.DELETE('/v1/pairings/{code}/position', { params: { path: { code: code.trim().toUpperCase() } } })
  }

  return (
    <main className="mx-auto flex max-w-md flex-col gap-4 p-6">
      <h1 className="text-2xl font-bold">Share your location with Travel Goggles</h1>
      <p>Your glasses use it to put the nearest airport first. It is kept for 2 minutes at most and never stored.</p>
      <form className="flex flex-col gap-3" onSubmit={share}>
        <label className="flex flex-col gap-1 font-semibold">
          Code from your glasses
          <input
            className="rounded-lg border-2 border-slate-400 bg-transparent px-3 py-2 text-2xl tracking-widest uppercase"
            value={code}
            maxLength={6}
            autoCapitalize="characters"
            autoComplete="off"
            spellcheck={false}
            disabled={sharing}
            onInput={(e) => setCode((e.target as HTMLInputElement).value)}
          />
        </label>
        {sharing ? (
          <button type="button" className="rounded-lg bg-slate-700 px-4 py-3 text-lg font-semibold text-white" onClick={() => void stop()}>
            Stop sharing
          </button>
        ) : (
          <button type="submit" className="rounded-lg bg-teal-700 px-4 py-3 text-lg font-semibold text-white">
            Share my location
          </button>
        )}
      </form>
      <p role={status.alert ? 'alert' : 'status'}>{status.text}</p>
    </main>
  )
}
