# travel-goggles

Travel Goggles: walking directions to your gate on Ray-Ban Display glasses. Pick the airport (Washington Dulles,
IAD, Dallas/Fort Worth, DFW, behind `DFW_DIRECTIONS`, and Brisbane, BNE, behind `BNE_DIRECTIONS`), type your gate, pick where you are starting from (a
security checkpoint, a station of the airport's train, the AeroTrain, the Skylink or the Airtrain, or a gate), and see the route on a map of the terminal with the distance on foot, about how long it takes, and the steps.
No sign-in: anyone with the address can open it (see `docs/decisions/0001-stack.md`).

## Run it locally

Needs Go and Node 22 or later.

```sh
make web                     # install, lint, typecheck, test and build the UI into web/dist
go run ./cmd/travel-goggles  # serves the API and the UI on http://localhost:8080 ($PORT)
```

`npm --prefix web run dev` serves the UI with hot reload on :5173 and proxies `/v1` to the Go service.

`make verify` is the gate CI runs: gofmt, build, vet, golangci-lint, tests and govulncheck for Go, then the UI's
lint, typecheck, tests, build and the first-load size check (under 300 KB and 15 requests).

After changing the API, run `make openapi`: it regenerates `openapi.yaml` from the code and the UI's client types
from it. A test fails when `openapi.yaml` drifts from the code.

## API

- `GET /v1/airports`: the airports covered, by code; with `?lat=&lon=`, nearest first with each one's `distanceKm`.
- `POST /v1/pairings`, `PUT` and `DELETE /v1/pairings/{code}/position`, `GET /v1/pairing/position`: the phone's
  location relayed to the glasses (behind `PHONE_LOCATION`, 404 while it is off). The glasses make a pairing and get
  a 6-character code to show and a token only they hold; the phone page (`/phone.html`) sends its position with the
  code; the glasses read it with the token in `X-Pairing-Token`. Held in memory only: a position expires 2 minutes
  after the phone last sent it, an unused pairing after 15 minutes, and at most 20,000 pairings are open (then 503).
  The relay lives in one copy of the app; a second replica would split pairings between them.
- `GET /v1/airports/{code}`: the airport's map (building outlines, in metres) and the places a traveler can pick.
- `GET /v1/airports/{code}/gates/{gate}`: a gate by the name typed; 404 with `suggestions` when there is no such gate.
- `GET /v1/airports/{code}/route?from=&to=`: the quickest route, by walking time at 1.3 m/s plus the airport's train ride time.
- `GET /v1/features`: the release flags that are on, such as `{"tripCard": false}`. It carries no traveler data.
- `GET /metrics`: Prometheus metrics. `/openapi.json` and `/openapi.yaml`: the API's description.

## Settings

| Variable       | Default | What it does                                                           |
|----------------|---------|------------------------------------------------------------------------|
| `PORT`         | `8080`  | The port to serve on.                                                  |
| `MEMORY_LIMIT` | none    | The container's memory limit in bytes; the binary sets GOMEMLIMIT to 90%. |
| `ZONE`         | empty   | The zone's name, written on every request's log line.                  |
| `TRIP_CARD`    | `false` | Release flag: the trip card (departure time, confirmation code, check-in and boarding countdowns, the boarding line on directions). What the traveler types stays in the glasses' storage and never reaches the server. Retire by 2027-03-31. |
| `OPEN_MAP`     | `false` | Release flag: draw the airport's real terminal outlines and gates from OpenStreetMap under the route, credited on screen; the schematic when they can't be fetched or lined up (the log says why). Retire by 2027-04-30. |
| `WALKING_VIEW` | `false` | Release flag: open the walking view on start, showing only the next turn and the feet to it, with the flight (from the trip card) and gate dim beneath; a press moves on, Back or Map returns to the map. Retire by 2027-05-31. |
| `PHONE_LOCATION` | `false` | Release flag: *Use my phone's location* on the airport screen and the phone page at `/phone.html`; with a shared position the airport list is nearest first with distances. Positions are held in memory only and never logged. Retire by 2027-04-30. |
| `TURN_BY_LOCATION` | `false` | Release flag: with a position shared (`PHONE_LOCATION`) accurate to 50 m, the walking view counts the feet down to the next turn and moves on by itself within 15 m of it or once past it; Next still works. Each route turn gets its real-world latitude and longitude for this, only when `OPEN_MAP` is on and the map lines up; otherwise the view stays on taps. The position is compared on the glasses only. Retire by 2027-06-30. |
| `OPEN_MAP_ROUTE` | `false` | Release flag, on only with `OPEN_MAP`: once the real map lines up, the route runs through the gates where OpenStreetMap puts them (a gate it lacks spaced between its placed neighbours by number; one over 150 m from its schematic spot not used, logged), with the distance and turns in real metres and the footnote "Map, gates and distances from OpenStreetMap". The schematic's route when the map can't be had. Retire by 2027-09-30. |
| `OPEN_MAP_PLACES` | `false` | Release flag, on only with `OPEN_MAP_ROUTE` and `OPEN_MAP`: the route also starts at, boards and leaves the train at the security checkpoints and AeroTrain, Skylink and Airtrain stations where OpenStreetMap puts them (the match nearest the schematic spot; none within 150 m keeps the schematic spot, logged). Retire by 2027-09-30. |
| `OVERPASS_URL` | `https://overpass-api.de/api/interpreter` | The Overpass API the real map is fetched from, while `OPEN_MAP` is on. |
| `PHONE_LOCATION` | `false` | Release flag: *Use my phone's location* on the airport screen and the phone page at `/phone.html`; with a shared position the airport list is nearest first with distances. Positions are held in memory only and never logged. Retire by 2027-04-30. |
| `DFW_DIRECTIONS` | `false` | Release flag: serve Dallas/Fort Worth (DFW) with its Skylink legs; while off, DFW is not listed and `GET /v1/airports/DFW` answers 404. Retire by 2027-07-31. |
| `WAITING_VIEW` | `false` | Release flag: the waiting view, only the gate and the time boarding starts on a black screen, from a Waiting button on every screen, and by itself once per route on reaching the gate (with `WALKING_VIEW` and `TURN_BY_LOCATION`); one press goes back. Adds an optional Gate to the trip card, kept on the glasses. Retire by 2027-06-30. |
| `BNE_DIRECTIONS` | `false` | Release flag: serve Brisbane (BNE), its International and Domestic Terminals joined by an Airtrain leg; while off, BNE is not listed and `GET /v1/airports/BNE` answers 404. Retire by 2027-08-31. |
| `BOARDING_VIEW` | `false` | Release flag, on only with `TRIP_CARD`: optional Seat and Group on the trip card, kept on the glasses and never sent, and a boarding view that opens by itself once per departure when boarding starts (40 min before), showing the gate and flight and the seat and group in large type; one press goes back, to the map when it opened over walking or waiting. Retire by 2027-07-31. |
| `CABIN_OVERVIEW` | `false` | Release flag, on only with `BOARDING_VIEW` and `TRIP_CARD`: a simple outline of the cabin under the seat on the boarding view, with the trip card's seat marked and "Row 23 · Seat C" beneath; none when no seat is typed or the seat can't be placed. Retire by 2027-08-31. |

## How it ships

Buildpacks build one image per commit on main from `project.toml` (Node builds `web/`, then Go builds
`cmd/travel-goggles`, which embeds it). Infrared's chart deploys it to `travel-goggles-rc`, then on approval to
`travel-goggles-production`. Both zones are set Public in Infrared (the glasses can't complete a sign-in).

## Add it to the glasses

In the Meta AI app: App Settings, App connections, Add a Web App, and give it the zone's address. Then open Travel
Goggles from the glasses' apps.

## Airport data

`internal/airports/data/iad.json`, `dfw.json` and `bne.json` are schematics of IAD, of DFW's Terminals A to E and of
BNE's International and Domestic Terminals traced by hand, not surveyed, and their train ride times (`trainName`:
AeroTrain, Skylink, Airtrain, the Airtrain's including an average wait) are estimates; each says so in the file. BNE's
terminals are joined only by the Airtrain, never by a walk.
A file with train edges must name its train, or loading fails. Its `location` is the airport's published reference point, used only to sort
airports by distance; every airport file must carry one, or loading fails. Nothing a traveler types is stored. With
`OPEN_MAP` on, the map's outlines come from OpenStreetMap (© OpenStreetMap contributors, ODbL), fetched by the
server, kept in memory for a day and never written to disk; the route still follows the schematic's walkways. With
`OPEN_MAP_ROUTE` on too and the map lined up, the route runs through the gates where OpenStreetMap puts them and its
distance and turns are in real metres; the gate rows in the files stay the fallback and the source of gate numbers.
With `OPEN_MAP_PLACES` on as well, checkpoints and stations sit where OpenStreetMap puts them, found by each node's
estimated `osm` matcher; a file with matchers must say where they come from (`osmPlacesSource`), or loading fails.
