# Draw the space map at request time

## Why

Lars opened the profile and the map was seven hours behind the real sky. The section is
hidden (4ca2060) and the schedule paused (3ddc968) until the map can show the current sky.

## What went wrong, measured

Two things stack, and neither shows up in testing:

1. **The `*/30` cron does not run every 30 minutes.** Over the last 200 scheduled runs
   (2026-10-06 to 2026-11-19) the gap between runs was 2.0 h at best, **4.9 h median**,
   7.6 h at p90 and 10.6 h at worst. That is about five runs a day against the 48 asked
   for. GitHub throttles scheduled workflows on a quiet repo, and nothing in the run list
   says so: every run is green.
2. **The baked clock is anchored to build time, not load time.** A negative
   `animation-delay` puts the night side where it was when the file was built, and CSS
   then advances it from the moment the page loads. CSS has no wall clock, so the file
   cannot catch up to now. Error on load equals the age of the file, so the old README
   claim ("keeps sweeping west even between rebuilds") was only true while a tab stays
   open.

Caching is not the problem. `raw.githubusercontent.com` images are not routed through
camo at all (the profile HTML links them directly) and carry `max-age=300`.

## Options

| | Lag on load | Needs | Verdict |
|---|---|---|---|
| CSS-only fix | n/a | | Impossible. CSS cannot read the time, and the animation timeline starts at load. |
| External cron → `workflow_dispatch` every 15 min | ≤ ~22 min (15 trigger + 1-2 run + 5 raw cache) | cron-job.org account, a PAT stored there, ~96 runs a day | Better, still a snapshot, still leans on Actions queueing. |
| Pre-rendered frames + redirect by hour | ≤ frame step | a server to pick the frame | Strictly worse than drawing on request. |
| **Draw on request** | **~0 for sun, night and ISS; feeds ≤ 15 min** | a free Vercel project | **Chosen.** |

### Why drawing on request works through camo

Images from any host other than GitHub go through camo, and camo passes the origin's
`Cache-Control` through and refetches when told not to cache. Measured on this profile's
own view counter: camo answered `cache-control: max-age=0, no-cache, no-store,
must-revalidate`, `x-cache: MISS`, `age: 0`. The counter increments per view, so that is
camo fetching the origin every time. GitHub's docs give the same fix for stale images:
have the origin return `Cache-Control: no-cache`.

Camo's fetch timeout is not documented (the open-source camo defaults to 10 s). Design
for a few seconds and check on the live profile.

### Host

Vercel Hobby. The Go runtime (Beta) runs a plain `net/http` server that listens on
`PORT`, from a `main.go` next to `go.mod`, which is exactly the shape of
`tools/space-map`. Standard library only, so nothing to vendor. capsule-render and
github-readme-stats already serve this profile from Vercel.

Rejected: Cloudflare Workers (no native Go; WASM on a 10 ms CPU free tier, and decoding
the OVATION grid alone takes longer), Render free (sleeps, 30-60 s wake, camo gives up),
Cloud Run (needs a billing account), Fly (no free tier).

This reverses the space-map plan's "Actions over a hosted renderer" decision. That one
was made on the assumption that the cron fires roughly on time; it does not.

## Approach

- **Same renderer, two front ends.** `main.go` keeps writing `dist/space-map.svg`.
  `-listen` (defaulting to `:$PORT` when the host sets it) serves `GET /space-map.svg`
  instead, drawn for the instant the request arrived. One code path, so the workflow's
  sanitizer checks on the file still vouch for what the server sends.
- **Split fetching from drawing.** Today each layer fetches its own feed in turn, so a
  map takes the sum of four round trips. Fetch the four feeds side by side first, then
  draw from the answers. A cold request then costs the slowest feed, not all of them.
- **Reuse a fresh answer.** `Client.Fresh` serves a stored copy younger than 15 minutes
  without asking upstream. Launch Library allows about fifteen anonymous requests an hour
  per address, and a burst of views should not spend them. Zero (the generator) keeps
  going live every run.
- **A deadline per view.** Upstream gets 4 s. A feed that misses it drops its layer for
  that one view, the same degradation the generator already has. Measured from the dev
  machine: Celestrak 0.7 s, GFZ 0.1 s, SWPC 0.2 s, Launch Library 2.9 s (mirror 1.8 s).
- **`Cache-Control: no-cache, no-store, must-revalidate, max-age=0`**, the same header the
  view counter sends.

## Steps

- [x] M0. This file.
- [x] M1. `main.go`: fetch all feeds concurrently into one struct, layers draw from it.
      Output byte-identical to the old code for the same instant, clean under `-race`.
- [x] M2. `sources.Client.Fresh`, with a test that a young copy never reaches upstream.
- [x] M3. `serve.go` + `-listen`, handler test (status, type, no-store, drawn at the
      request's instant), `vercel.json`. Run locally and curl it: cold view 1.7 s, warm
      65 ms, subsolar point 39.1E at 09:08 UTC (hand calculation 39.4E), sanitizer clean.
- [x] M4. The SVG `<desc>` stops promising a 30-minute rebuild.
- [x] M5. Workflow drops the paused schedule and stays as CI: tests, sanitizer checks, and
      a static copy on `space`. Docs: the lessons above go into `profile-readme.md`.
- [ ] M6. **Lars:** import `LqrsLT/LqrsLT` on vercel.com, Root Directory
      `tools/space-map`, framework preset Go. Note the production URL.
- [ ] M7. README: restore the section with `https://<project>.vercel.app/space-map.svg`
      and a paragraph that no longer claims a rebuild cadence. Only once M6 answers 200,
      a broken image on the profile is the one outcome not allowed.
- [ ] M8. Verify on github.com/LqrsLT: the night side matches the real terminator at load,
      and still does on a reload hours later. Note how long the image takes to appear.

## Verification

```bash
cd tools/space-map && go test ./...
go run . -listen :8080 &
curl -sI localhost:8080/space-map.svg            # 200, image/svg+xml, no-store
curl -s localhost:8080/space-map.svg | grep -o '<desc>[^<]*'   # today's time, to the minute
```

## Open questions

- Camo's real timeout. If cold views come back broken, the budget is the first knob, and a
  snapshot from the workflow as a cold-start seed is the second.
- Does SWPC answer Vercel's addresses? If not, the Kp oval carries the aurora layer there,
  which is what it was built for.
- A cold instance gets no benefit from `Fresh`, so every first view after idle pays the
  slowest feed. Measure it on the live profile before doing anything about it.
