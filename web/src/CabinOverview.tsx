// The seats across a row, window to window, with null for an aisle. A to F is a narrow body, 3-3; a letter past F
// is a wide body, 3-4-3. I is never a seat letter, and neither is anything past K.
const NARROW = ['A', 'B', 'C', null, 'D', 'E', 'F']
const WIDE = ['A', 'B', 'C', null, 'D', 'E', 'F', 'G', null, 'H', 'J', 'K']

// placeSeat answers a seat's row, letter and the row across it, such as 23C on a 3-3 cabin, or null when the outline
// can't place it: no seat, a row outside 1 to 99, or a letter no layout has.
export function placeSeat(seat: string | null | undefined) {
  const m = /^(\d{1,3})([A-Z])$/.exec(seat ?? '')
  if (!m) return null
  const row = Number(m[1])
  const letter = m[2]
  if (row < 1 || row > 99) return null
  const across = NARROW.includes(letter) ? NARROW : WIDE.includes(letter) ? WIDE : null
  return across && { row, letter, across }
}

// The drawing, in its own units: a 560 x 130 box, the fuselage 20 to 120 high with its nose on the left, and the seats
// between x 56 and 536.
const W = 560
const H = 130
const LEFT = 56
const SPAN = 480
const TOP = 26
const DEPTH = 88

// CabinOverview draws a generic cabin, sideways with the nose on the left, and marks the seat the trip card holds in
// the accent colour with its row above it; every other seat is a dim outline on black. Beneath it, "Row 23 · Seat C"
// repeats the seat. It draws nothing for a seat it can't place. It is a picture inside the boarding view's Back
// button, so it is hidden from assistive technology.
export function CabinOverview(props: { seat?: string | null }) {
  const placed = placeSeat(props.seat)
  if (!placed) return null
  const { row, letter, across } = placed
  const rows = Math.max(30, row)
  const pitch = SPAN / rows
  const slot = DEPTH / across.length
  // Facing the nose, A is on the left, which is the bottom of the drawing.
  const y = (i: number) => TOP + DEPTH - (i + 1) * slot + slot * 0.125
  const x = (r: number) => LEFT + (r - 1) * pitch + pitch * 0.15
  const seats = Array.from({ length: rows }, (_, k) => k + 1).flatMap((r) =>
    across.map((l, i) => {
      if (!l) return null
      const marked = r === row && l === letter
      return (
        <rect
          key={`${r}${l}`}
          data-testid={marked ? 'cabin-seat' : undefined}
          data-row={r}
          data-letter={l}
          x={x(r)}
          y={y(i)}
          width={pitch * 0.7}
          height={slot * 0.75}
          className={marked ? 'fill-accent' : 'stroke-dim fill-none'}
          strokeWidth={marked ? undefined : 0.75}
        />
      )
    }),
  )

  return (
    <span data-testid="cabin-overview" className="flex flex-col items-center gap-1">
      <svg
        aria-hidden="true"
        data-layout={across === NARROW ? '3-3' : '3-4-3'}
        viewBox={`0 0 ${W} ${H}`}
        width={W}
        height={H}
      >
        <path
          d="M 50 20 H 540 Q 556 20 556 36 V 104 Q 556 120 540 120 H 50 Q 14 120 4 70 Q 14 20 50 20 Z"
          className="stroke-light fill-none"
          strokeWidth={2}
        />
        {seats}
        <text x={x(row) + pitch * 0.35} y={14} textAnchor="middle" className="fill-accent text-sm">
          {row}
        </text>
      </svg>
      <span data-testid="cabin-caption" className="text-dim text-xl">
        Row {row} · Seat {letter}
      </span>
    </span>
  )
}
