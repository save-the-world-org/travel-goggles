import type { components } from './api/schema'

type Outline = components['schemas']['Outline']
type Leg = components['schemas']['Leg']
type Pt = number[] | null

// MapView draws the terminal and concourses and the route as plain SVG, in metres from the airport's centre point
// (y up, so it is flipped). Walking legs are solid, train legs dashed. gates, from OpenStreetMap, are small dim dots.
// Nothing is filled light: on the see-through display a light area hides the world behind it.
export function MapView({ outlines, legs, gates = [] }: { outlines: Outline[]; legs: Leg[]; gates?: Pt[] }) {
  const pts = (list: Pt[] | null | undefined): [number, number][] =>
    (list ?? []).filter((p): p is number[] => !!p && p.length >= 2).map((p) => [p[0], -p[1]])
  const all = [...outlines.flatMap((o) => pts(o.points)), ...legs.flatMap((l) => pts(l.path))]
  if (all.length === 0) return null
  const xs = all.map((p) => p[0])
  const ys = all.map((p) => p[1])
  const pad = 40
  const minX = Math.min(...xs) - pad
  const minY = Math.min(...ys) - pad
  const w = Math.max(...xs) + pad - minX
  const h = Math.max(...ys) + pad - minY
  const line = (p: [number, number][]) => p.map((q) => q.join(',')).join(' ')
  const route = legs.flatMap((l) => pts(l.path))
  const start = route[0]
  const end = route[route.length - 1]

  return (
    <svg
      role="img"
      aria-label="Map of the terminal with your route"
      viewBox={`${minX} ${minY} ${w} ${h}`}
      className="h-[260px] w-full"
    >
      {outlines.map((o, i) => (
        <polygon
          key={i}
          data-testid="outline"
          points={line(pts(o.points))}
          className="fill-none stroke-dim"
          strokeWidth={1.5}
          vectorEffect="non-scaling-stroke"
        />
      ))}
      {pts(gates).map((g, i) => (
        <circle key={i} data-testid="map-gate" cx={g[0]} cy={g[1]} r={h / 150} className="fill-dim" />
      ))}
      {legs.map((l, i) => (
        <polyline
          key={i}
          data-testid="route-line"
          points={line(pts(l.path))}
          className="fill-none stroke-accent"
          strokeWidth={4}
          strokeDasharray={l.train ? '8 6' : undefined}
          strokeLinecap="round"
          strokeLinejoin="round"
          vectorEffect="non-scaling-stroke"
        />
      ))}
      {start && <circle cx={start[0]} cy={start[1]} r={h / 60} className="fill-light" />}
      {end && <circle cx={end[0]} cy={end[1]} r={h / 40} className="fill-accent" />}
    </svg>
  )
}
