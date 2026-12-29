import { useEffect, useState } from 'react'
import { AirportStep } from './AirportStep'
import { GateStep } from './GateStep'
import { Directions } from './Directions'
import { TripCard } from './TripCard'
import { loadTrip } from './trip'
import { useFeatures, type Place } from './api/client'

// The screens, each one history entry at most: the glasses' host allows five, and Back is history.back().
type Screen = 'airport' | 'gate' | 'directions' | 'trip'

function screenOf(state: unknown): Screen {
  const s = (state as { screen?: Screen } | null)?.screen
  return s === 'gate' || s === 'directions' || s === 'trip' ? s : 'airport'
}

export function App() {
  const { tripCard } = useFeatures()
  const [screen, setScreen] = useState<Screen>(() => screenOf(history.state))
  const [airport, setAirport] = useState<string | null>(null)
  const [gate, setGate] = useState<Place | null>(null)
  const [start, setStart] = useState<Place | null>(null)

  useEffect(() => {
    const onPop = (e: PopStateEvent) => setScreen(screenOf(e.state))
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  const go = (next: Screen) => {
    history.pushState({ screen: next }, '')
    setScreen(next)
  }

  // The trip card needs none of the choices, so it survives a reload.
  if (screen === 'trip' && tripCard) {
    return <TripCard />
  }
  // A reload mid-flow has lost the choices: start again from the airport.
  if (screen === 'directions' && airport && gate && start) {
    const departure = tripCard ? loadTrip()?.departure || null : null
    return <Directions airport={airport} from={start} to={gate} departure={departure} />
  }
  if (screen !== 'airport' && airport) {
    return (
      <GateStep
        airport={airport}
        gate={gate}
        onGate={setGate}
        onTrip={tripCard ? () => go('trip') : undefined}
        onStart={(p) => {
          setStart(p)
          go('directions')
        }}
      />
    )
  }
  return (
    <AirportStep
      onChoose={(code) => {
        if (code !== airport) setGate(null)
        setAirport(code)
        go('gate')
      }}
    />
  )
}
