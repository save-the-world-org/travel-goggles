import { useFocusOnMount } from './focus'
import { clock, UNKNOWN } from './format'
import { boardingStarts, departureAt, useNow } from './trip'

// WaitingView shows only the gate and the time boarding starts, small and light on black, for waiting at the gate
// or the bar. The whole screen is one Back button, so a touchpad press (Enter) goes back. gate is the trip card's;
// without one, chosen is the gate being walked to, such as "Gate B41". departure is the trip card's "HH:MM".
export function WaitingView(props: { gate?: string | null; chosen?: string | null; departure?: string | null }) {
  const { gate, chosen, departure } = props
  const now = useNow()
  const back = useFocusOnMount<HTMLButtonElement>()
  const shown = gate || chosen?.replace(/^Gate\s+/, '') || UNKNOWN
  const boarding = departure ? clock(boardingStarts(departureAt(now, departure))) : UNKNOWN

  return (
    <main className="mx-auto flex min-h-[600px] w-[600px] max-w-full">
      <h1 className="sr-only">Waiting</h1>
      <button
        type="button"
        aria-label="Back"
        ref={back}
        onClick={() => history.back()}
        className="text-light flex min-h-[600px] w-full flex-col items-center justify-center gap-1 bg-transparent text-base focus:outline-none"
      >
        <span data-testid="waiting-gate">Gate {shown}</span>
        <span data-testid="waiting-boarding">Boarding starts {boarding}</span>
      </button>
    </main>
  )
}
