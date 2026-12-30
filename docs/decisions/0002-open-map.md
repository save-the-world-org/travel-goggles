# 2. The real airport map from OpenStreetMap, fetched while running

Date: 2026-12-29. Status: accepted.

## Context

The directions screen draws IAD as a hand-traced schematic (decision 1), so it does not show the traveler where they
really are. The owner asked for the real airport from free, open map data, with its credit shown. Decision 1 planned
an OpenStreetMap import baked into the binary, but no build environment so far could reach OpenStreetMap.

## Decisions

- **Fetched by the server while running**, behind the `OPEN_MAP` release flag, off by default. `internal/osmmap`
  asks the Overpass API (`OVERPASS_URL`, the public instance by default; 10 s timeout; a User-Agent naming the app)
  for `aeroway=terminal` and `building=terminal` ways and `aeroway=gate` nodes with a `ref`, in a box around the
  airport (`osmBounds` in the airport's file). The glasses never ask OpenStreetMap: they get the outlines in
  `GET /v1/airports/{code}`, drawn as thin light lines on black, so no tiles, no light areas and no extra requests.
- **Lined up with the schematic by gate refs.** The outlines are projected to metres and fitted to the schematic's
  gates with a similarity transform (rotation, scale, offset; least squares), so they sit under the route the
  walkway graph gives. At least 3 matched gates and a mean residual under 60 m are needed. The outlines are then
  simplified (Douglas-Peucker, 3 m) and capped at 2000 points so the answer stays under 60 KB.
- **The schematic when it fails.** A fetch that fails, or a fit that does not hold, logs one warning saying why and
  leaves the schematic with its footnote. A map is kept for 24 hours; after a failure nothing is fetched for 5
  minutes, so a request waits on Overpass at most once.
- **ODbL.** The derived data is held in memory only, never written to disk or the image, and the screen shows
  "© OpenStreetMap contributors" whenever it is drawn. No traveler data is sent to OpenStreetMap.
- **Not Google Maps**: it needs an account, a key and paid terms, and the owner chose free, open data. **Not raster
  tiles on the glasses**: bright images on an additive display, requests past the 15-request budget, and
  OpenStreetMap's tile policy discourages app traffic.

## Later

Behind `OPEN_MAP_ROUTE` (with `OPEN_MAP`), the route now runs through the gates where OpenStreetMap puts them, lined
up like the outlines, and measures its distance and turns in real metres by the fit's scale; a gate OpenStreetMap
lacks is spaced between its row's placed neighbours by number, and one more than 150 m from its schematic spot is not
used. Behind `OPEN_MAP_PLACES` too, checkpoints and stations move to where OpenStreetMap puts them, picked by each
node's estimated `osm` matcher and lined up by the same gate-only fit, so the outlines and gates do not shift; one
OpenStreetMap lacks, or holds more than 150 m off, keeps its schematic spot. The hubs between them keep their
schematic spots, and the legs are still straight lines between places, not OpenStreetMap's indoor corridors. An import
subcommand that bakes a snapshot into the binary, as decision 1 planned, can replace the fetch once a build can reach
OpenStreetMap.
