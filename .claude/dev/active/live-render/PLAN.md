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
| **Draw on request** | **~0 for sun, night and ISS; feeds ≤ ~10 min** | the Pi 5 and a Cloudflare Tunnel | **Chosen.** |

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

The Raspberry Pi 5 at home, at `https://space.larstokkie.com/`, behind a Cloudflare
Tunnel. The domain's DNS is already on Cloudflare, so the tunnel needs no port forwarding,
keeps the home address private and terminates TLS. The server runs as a container named
`space` on cloudflared's Docker network, reached as `http://space:59453` like the other
tunnel services, with no published ports (`tools/space-map/deploy/`).

Vercel Hobby was the first pick and works too (its Go runtime runs a plain `net/http`
server on `PORT`). The Pi won on two counts: no new account, and a process that stays up,
so a background refresh keeps every feed warm and no view ever waits on upstream. On a
serverless host nearly every profile view would be a cold start paying the slowest feed,
and Launch Library has taken 26 s. The cost is uptime: if the Pi or the home line is down,
the profile shows a broken image, and Markdown has no fallback.

Also rejected: Cloudflare Workers (no native Go; WASM on a 10 ms CPU free tier, and
decoding the OVATION grid alone takes longer), Render free (sleeps, 30-60 s wake, camo
gives up), Cloud Run (needs a billing account), Fly (no free tier).

**Bot Fight Mode has to stay off** on the zone. Camo is a bot, Bot Fight Mode answers it
with a challenge page, and Cloudflare's docs say WAF rules cannot exempt one hostname.

This reverses the space-map plan's "Actions over a hosted renderer" decision. That one
was made on the assumption that the cron fires roughly on time; it does not.

## Approach

- **Same renderer, two front ends.** `main.go` keeps writing `dist/space-map.svg`.
  `-listen` serves `GET /` instead, drawn for the instant the request arrived. Any other
  path is a 404, so a favicon request does not cost a map. One code path, so the workflow's
  sanitizer checks on the file still vouch for what the server sends.
- **Split fetching from drawing.** Today each layer fetches its own feed in turn, so a
  map takes the sum of four round trips. Fetch the four feeds side by side first, then
  draw from the answers. A cold request then costs the slowest feed, not all of them.
- **Keep the feeds warm.** A background loop fetches every feed every 10 minutes with
  no `Fresh` window, so it always goes live and stores what it gets. Views read through a
  client with `Fresh` at 30 minutes, which rides out a missed refresh. Launch Library
  allows about fifteen anonymous requests an hour per address, so views must not reach it.
- **A deadline per view.** Only matters when the cache is cold or stale: upstream gets
  4 s, and a feed that misses it drops its layer for that one view. Measured from the dev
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
- [x] M6. Move the host to the Pi: root route, background refresh, `-cache` for the
      server, `vercel.json` gone, Docker image (distroless, nonroot) and compose file
      joining cloudflared's network, `deploy/README.md`. Locally every view took 65-74 ms
      off the warm cache. The image is unbuilt so far: no Docker daemon on the dev machine.
- [ ] M7. **Lars:** `docker compose up -d --build` on the Pi and add the public hostname
      `space.larstokkie.com` → `http://space:59453`, per `deploy/README.md`.
      Check `curl -sI https://space.larstokkie.com/`: 200, `image/svg+xml`, `no-store`,
      `cf-cache-status` not `HIT`.
- [ ] M8. README: restore the section with `https://space.larstokkie.com/` and a
      paragraph that no longer claims a rebuild cadence. Only once M7 answers 200, a
      broken image on the profile is the one outcome not allowed.
- [ ] M9. Verify on github.com/LqrsLT: the night side matches the real terminator at load,
      and still does on a reload hours later. Note how long the image takes to appear.

## Verification

```bash
cd tools/space-map && go test ./...
go run . -listen 127.0.0.1:8080 &
curl -sI 127.0.0.1:8080/                         # 200, image/svg+xml, no-store
curl -s 127.0.0.1:8080/ | grep -o '<desc>[^<]*'  # today's time, to the minute
```

## Open questions

- Camo's real timeout. With a warm cache a view is answered in well under a second, so
  this should only bite straight after a restart.
- Home uptime. If the profile shows a broken map, check the Pi and `cloudflared` first.
  A free uptime monitor on `space.larstokkie.com` would say so before a visitor does.
