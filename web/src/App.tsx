import { useCallback, useEffect, useState } from 'react'
import { AirportStep } from './AirportStep'
import { usePhoneLocation } from './PhoneLocation'
import { GateStep } from './GateStep'
import { Directions } from './Directions'
import { TripCard } from './TripCard'
import { WalkingView } from './WalkingView'
import { loadTrip } from './trip'
import { useFeatures, type Place } from './api/client'

// The screens, each one history entry at most: the glasses' host allows five, and Back is history.back().
type Screen = 'airport' | 'gate' | 'directions' | 'walking' | 'trip'

function screenOf(state: unknown): Screen {
  const s = (state as { screen?: Screen } | null)?.screen
  return s === 'gate' || s === 'directions' || s === 'walking' || s === 'trip' ? s : 'airport'
}

export function App() {
  const { tripCard, walkingView, startFromHere, turnByLocation } = useFeatures()
  // The pairing lives here, so it survives leaving the airport screen and its position reaches the walking view.
  const phone = usePhoneLocation()
  const token = startFromHere && phone.pairing && !phone.expired ? phone.pairing.token : null
  const fix = turnByLocation && !phone.expired ? phone.position : null
  const [screen, setScreen] = useState<Screen>(() => screenOf(history.state))
  const [airport, setAirport] = useState<string | null>(null)
  const [gate, setGate] = useState<Place | null>(null)
  const [start, setStart] = useState<Place | null>(null)
  // The walking view's turn lives here, so it survives a trip to the map and back.
  const [turn, setTurn] = useState(0)

  useEffect(() => {
    const onPop = (e: PopStateEvent) => setScreen(screenOf(e.state))
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  // A turn reached by location moves the walk on, never back, and adds no history entry.
  const reach = useCallback((i: number) => setTurn((t) => Math.max(t, i)), [])

  const go = (next: Screen) => {
    history.pushState({ screen: next }, '')
    setScreen(next)
  }

  // The trip card needs none of the choices, so it survives a reload.
  if (screen === 'trip' && tripCard) {
    return <TripCard />
  }
  // A reload mid-flow has lost the choices: start again from the airport.
  if (screen === 'walking' && walkingView && airport && gate && start) {
    const flight = tripCard ? loadTrip()?.flight || null : null
    return (
      <WalkingView
        airport={airport}
        from={start}
        to={gate}
        token={token}
        turn={turn}
        flight={flight}
        fix={fix}
        onNext={() => setTurn((t) => t + 1)}
        onReach={reach}
      />
    )
  }
  if ((screen === 'directions' || screen === 'walking') && airport && gate && start) {
    const departure = tripCard ? loadTrip()?.departure || null : null
    return (
      <Directions
        airport={airport}
        from={start}
        to={gate}
        token={token}
        departure={departure}
        onWalk={walkingView ? () => go('walking') : undefined}
      />
    )
  }
  if (screen !== 'airport' && airport) {
    return (
      <GateStep
        airport={airport}
        gate={gate}
        token={token}
        onGate={setGate}
        onTrip={tripCard ? () => go('trip') : undefined}
        onStart={(p) => {
          setStart(p)
          setTurn(0)
          // With the walking view, the map sits one Back behind it: one history entry each.
          if (walkingView) history.pushState({ screen: 'directions' }, '')
          go(walkingView ? 'walking' : 'directions')
        }}
      />
    )
  }
  return (
    <AirportStep
      phone={phone}
      onChoose={(code) => {
        if (code !== airport) setGate(null)
        setAirport(code)
        go('gate')
      }}
    />
  )
}
