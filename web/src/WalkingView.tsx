import { useEffect, useRef } from 'react'
import { useRoute, type Place } from './api/client'
import type { components } from './api/schema'
import { feet, UNKNOWN } from './format'
import { progress, type Fix } from './progress'

type Turn = components['schemas']['Turn']

const WORDS: Record<string, string> = { left: 'Left', right: 'Right', straight: 'Straight' }

// Arrow is the turn drawn in light strokes only: on the see-through display a filled light area hides the world.
function Arrow({ direction }: { direction?: string }) {
  const paths: Record<string, string> = {
    straight: 'M24 42V8M12 20 24 8l12 12',
    left: 'M34 42V22a6 6 0 0 0-6-6H10M20 6 10 16l10 10',
    right: 'M14 42V22a6 6 0 0 1 6-6h18M28 6l10 10-10 10',
    train: 'M14 8h20v24H14zM14 22h20M18 38l-4 4M30 38l4 4',
    arrive: 'M24 44s14-12 14-24a14 14 0 0 0-28 0c0 12 14 24 14 24zM24 25a5 5 0 1 0 0-10 5 5 0 0 0 0 10z',
  }
  const d = direction ? paths[direction] : undefined
  if (!d) return null
  return (
    <svg viewBox="0 0 48 48" className="stroke-light h-20 w-20 fill-none" strokeWidth={3} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={d} />
    </svg>
  )
}

// what says the turn in words: Left, Right or Straight, or the server's words for a train ride and the arrival.
function what(t: Turn | undefined): string {
  if (!t) return UNKNOWN
  return WORDS[t.direction] ?? (t.step || UNKNOWN)
}

// WalkingView shows only the turn at index turn and the feet to it, with the gate and flight dim beneath, for a
// glance while walking. Next moves on (Enter on the touchpad); Map and Back return to the directions map. With a
// usable fix and turns placed in the real world (TURN_BY_LOCATION), the feet are the live distance to the turn, and
// reaching it moves on by itself through onReach; otherwise the route's feet show and only Next moves on.
export function WalkingView(props: {
  airport: string
  from: Place
  to: Place
  // token is the pairing's, which a route from where the phone is needs.
  token?: string | null
  turn: number
  flight?: string | null
  fix?: Fix | null
  onNext: () => void
  onReach?: (turn: number) => void
  // onArrive is called once the shared position is within reach of the arrival; onWaiting, behind WAITING_VIEW,
  // opens the waiting view by hand.
  onArrive?: () => void
  onWaiting?: () => void
}) {
  const { airport, from, to, token, turn, flight, fix = null, onNext, onReach, onArrive, onWaiting } = props
  const route = useRoute(airport, from.id, to.id, token)
  const turns = route.data?.turns ?? []
  const live = progress(turns, Math.max(0, Math.min(turn, turns.length - 1)), fix)
  const i = live.index
  const t = turns[i] as Turn | undefined
  // A turn reached is kept in App, so it survives a trip to the map and back; it only ever moves forward.
  useEffect(() => {
    if (i > turn) onReach?.(i)
  }, [i, turn, onReach])
  useEffect(() => {
    if (live.arrived) onArrive?.()
  }, [live.arrived, onArrive])
  const hasNext = i < turns.length - 1
  const next = useRef<HTMLButtonElement>(null)
  const map = useRef<HTMLButtonElement>(null)
  // Next has focus while there is a turn to move on to, so a press moves on; at the gate, Map has it.
  useEffect(() => {
    ;(hasNext ? next : map).current?.focus()
  }, [hasNext])

  return (
    <main className="mx-auto flex min-h-[600px] w-[600px] max-w-full flex-col items-center gap-3 p-4">
      <h1 className="sr-only">Walking to {to.name}</h1>
      <div className="flex flex-1 flex-col items-center justify-center gap-2 text-center" aria-live="polite">
        <Arrow direction={t?.direction} />
        <p className="text-3xl font-bold" data-testid="turn">
          {what(t)}
        </p>
        <p className="text-2xl" data-testid="turn-feet">
          {feet(live.feet ?? t?.feet)}
        </p>
        {route.isError && <p role="alert">{route.error.message}</p>}
      </div>
      <div className="flex w-full gap-2">
        {hasNext && (
          <button type="button" className="choice text-center" ref={next} onClick={onNext}>
            Next
          </button>
        )}
        <button type="button" className="choice text-center" ref={map} onClick={() => history.back()}>
          Map
        </button>
        {onWaiting && (
          <button type="button" className="choice text-center" onClick={onWaiting}>
            Waiting
          </button>
        )}
      </div>
      <p className="text-dim text-xs">{[flight, to.name].filter(Boolean).join(' · ')}</p>
    </main>
  )
}
