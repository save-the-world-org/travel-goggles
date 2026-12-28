# 1. The stack, open access and the airport data

Date: 2026-12-28. Status: accepted.

## Context

Travel Goggles gives a traveler walking directions to their gate on Ray-Ban Display glasses. The glasses run web
apps from an HTTPS address over a slow link (first load under 300 KB and 15 requests), on a 600 x 600 additive
display driven by arrow keys and Enter, as Hero Goggles found.

## Decisions

- **One Go service.** Go, `net/http`'s ServeMux behind huma v2 (OpenAPI, validation, problem-detail errors), with
  the UI's build embedded so one image serves both. Routing runs on the server, so the glasses never download the
  walkway graph; they only draw the route the API returns.
- **The UI.** React and TypeScript (strict), built by Vite, aliased to `preact/compat` as Hero Goggles is, to keep
  the first load small (about 75 KB today). Tailwind for styling, TanStack Query for server state, and a client
  generated from `openapi.yaml` with openapi-typescript and openapi-fetch. No router: the app has three screens kept
  as state, one history entry each. Tests are vitest with Testing Library (`@testing-library/preact`, as the app
  renders on Preact).
- **No database yet.** Nothing is stored. The airport data is read-only and ships in the binary.
- **Open access.** The org signs everyone in, but the glasses can't complete that sign-in, so the owner (john,
  2026-12-28) decided anyone with the address may open the app. The `travel-goggles-rc` and
  `travel-goggles-production` zones are set Public in Infrared. To keep that safe, the app stores nothing a traveler
  types: the confirmation code and flight details stay on their glasses and phone.
- **Airport data.** The plan was to import IAD's gates, checkpoints, AeroTrain stations and walkways from
  OpenStreetMap (ODbL). The build environment of the first version could not reach OpenStreetMap, so
  `internal/airports/data/iad.json` is a schematic traced by hand: positions in metres, gates spaced evenly along
  each concourse, AeroTrain ride times estimated. The file says so, and so does the directions screen. Replacing it
  with an OpenStreetMap import, with the ODbL attribution shown in the app, is a follow-up.
- **Delivery.** Paketo buildpacks from `project.toml` (Node builds `web/`, then Go), Infrared's chart, `$PORT` 8080,
  `GET /` answers 200.
