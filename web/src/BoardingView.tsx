import { CabinOverview, placeSeat } from './CabinOverview'
import { useFocusOnMount } from './focus'
import { UNKNOWN } from './format'

// BoardingView opens when boarding starts: the gate and flight, then the seat and boarding group in large type, light on
// black. A seat or group the trip card doesn't hold is left out, never a placeholder. The whole screen is one Back
// button, so a touchpad press (Enter) goes back. gate is the trip card's; without one, chosen is the gate being walked
// to, such as "Gate B41". flight, seat and group are the trip card's. With cabin (CABIN_OVERVIEW), an outline of the
// cabin with the seat marked goes beneath, when the seat is one it can place.
export function BoardingView(props: {
  gate?: string | null
  chosen?: string | null
  flight?: string | null
  seat?: string | null
  group?: string | null
  cabin?: boolean
}) {
  const { gate, chosen, flight, seat, group, cabin } = props
  const back = useFocusOnMount<HTMLButtonElement>()
  const shown = gate || chosen?.replace(/^Gate\s+/, '') || UNKNOWN

  return (
    <main className="mx-auto flex min-h-[600px] w-[600px] max-w-full">
      <h1 className="sr-only">Boarding</h1>
      <button
        type="button"
        aria-label="Back"
        ref={back}
        onClick={() => history.back()}
        className="text-light flex min-h-[600px] w-full flex-col items-center justify-center gap-2 bg-transparent focus:outline-none"
      >
        <span data-testid="boarding-gate" className="text-2xl">
          Gate {shown}
        </span>
        <span data-testid="boarding-flight" className="text-2xl">
          {flight || UNKNOWN}
        </span>
        {(seat || group) && (
          <span className="mt-6 flex gap-12">
            {seat && (
              <span data-testid="boarding-seat" className="flex flex-col items-center">
                <span className="text-dim text-xl">Seat</span>
                <span className="text-7xl font-bold">{seat}</span>
              </span>
            )}
            {group && (
              <span data-testid="boarding-group" className="flex flex-col items-center">
                <span className="text-dim text-xl">Group</span>
                <span className="text-7xl font-bold">{group}</span>
              </span>
            )}
          </span>
        )}
        {cabin && placeSeat(seat) && (
          <span className="mt-4">
            <CabinOverview seat={seat} />
          </span>
        )}
      </button>
    </main>
  )
}
