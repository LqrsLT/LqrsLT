# Live space map for the profile README

## Why

This repo already generates one animation: `.github/workflows/snake.yml` builds the
Platane/snk contribution snake and pushes SVGs to the `output` branch, embedded in
`README.md`. Lars wants a second one in the same spirit, but about space instead of commits.

A world map showing what the sky is doing right now: rocket launches, the path of the next
solar eclipse, where the aurora is visible, plus a day/night terminator, the ISS ground
track, and active meteor showers. Underneath it, a short static paragraph about why space
interests him.

It is a showpiece, not a monitoring tool. Nobody opens GitHub to decide whether to go
outside. So the map has to be legible at a glance: you see the eclipse band crossing a
continent, you see the aurora oval sitting over northern Europe, and you understand. No
personal observer marker, the geography does the explaining.

## Feasibility

Every source below was called for real before this plan was written.

| Source | Endpoint | Result |
|---|---|---|
| Launch Library 2.3.0 | `ll.thespacedevs.com/2.3.0/launches/upcoming/` | 200, 367 upcoming, `pad.latitude/longitude` present |
| Kp index (GFZ Potsdam) | `kp.gfz.de/app/json/?start=…&index=Kp` | 200, 3-hourly Kp array |
| ISS TLE | `celestrak.org/NORAD/elements/gp.php?CATNR=25544` | 200, current TLE |
| ISS position | `api.wheretheiss.at/v1/satellites/25544` | 200 (fallback source) |
| Eclipse paths | `eclipse.gsfc.nasa.gov/SEpath/SEpath2001/SE2026Aug12Tpath.html` | 200, lat/lon table at 120 s steps |
| Natural Earth 110m | `nvkelso/natural-earth-vector` GeoJSON | 200, 838 KB, 177 countries |
| NASA APOD / DONKI | `api.nasa.gov` with `DEMO_KEY` | 200 (not used in v1) |

NOAA SWPC is blocked from the dev machine. `services.swpc.noaa.gov` returns HTTP 202 with
an empty body on every path tried, with and without browser headers. That is an Akamai bot
wall. So the OVATION aurora probability grid is not the primary aurora source. Kp from GFZ
is, and the auroral oval gets derived from it. M5 re-probes SWPC from an Actions runner; if
it answers there, the real OVATION contour becomes an optional layer on top.

## Approach

### The idea that makes it feel live

Actions cron is best-effort and drifts 5-15 minutes. A 30-minute rebuild on its own gives a
map that is visibly wrong between runs. So the SVG carries its own clock.

Every periodic animation gets an `animation-duration` equal to its real-world period, and a
negative `animation-delay` equal to the time already elapsed in that cycle at generation
time.

```css
/* night side sweeps a real 24 h, the negative delay puts it at the right longitude on load */
.terminator { animation: sweep 86400s linear infinite; animation-delay: -49380s; }
```

The terminator genuinely tracks the sun and the ISS genuinely moves, inside a static file.
The rebuild only re-syncs the phase and refreshes data, so worst case error is about 30
minutes, roughly 7.5 degrees of longitude. Invisible at this scale.

### Layers, back to front

1. Background: the ocean itself, a dark blue gradient that goes deeper towards the poles.
   No starfield, see Decisions.
2. Graticule every 30 degrees, very faint.
3. Countries: Natural Earth 110m, pre-simplified into committed SVG path strings.
4. Night side: terminator polygon from the subsolar point, drawn twice side by side in a
   group translated by -W over 86400 s for a seamless loop. Translate-only is exact for a
   fixed solar declination, and declination is re-baked every run.
5. Aurora ovals: north and south rings around the geomagnetic poles. Equatorward boundary
   from the Kp table (Kp 0 at 66.5 degrees corrected geomagnetic latitude, about 2 degrees
   further south per Kp step, Kp 9 at 48). Green to teal gradient, 4 s opacity pulse. A
   label says the boundary in plain words, "visible down to ~55N, northern Netherlands".
6. Eclipse path: next solar eclipse as a filled band between northern limit, central line
   and southern limit. Umbra disc loops along the centre line in 12 s. Date, type and
   crossed regions labelled, so a fast demo loop cannot read as a live event.
7. Meteor showers: active showers get short diagonal streaks over the latitude band they
   are visible from, staggered so they do not fire in unison.
8. Launch pads: a dot per pad with a launch in the next 30 days. The next launch gets a
   pulsing ring, a label, and a small trajectory arc.
9. ISS: ground track polyline from the propagated TLE, plus a glowing dot riding it.
10. Chrome: legend and bottom ticker with next 3 launches, next eclipse, Kp and aurora
    reach, and the active shower. No title bar and no timestamp, see Decisions.

Canvas 1000x576. The map is a 1000x500 equirectangular projection running edge to edge,
`x = (lon+180)/360*W`, `y = (90-lat)/180*H`, with a legend and ticker band under it.

### Files

```
.github/workflows/space-map.yml
tools/space-map/
├── main.go                  # fetch, model, render, write dist/space-map.svg
├── internal/sources/        # launches, aurora, iss, eclipses, showers
├── internal/astro/          # sun position, terminator, auroral oval
├── internal/geo/            # equirectangular projection, antimeridian split
├── internal/render/         # theme, layers, svg, clock
├── data/                    # committed, generated once, never fetched at runtime
│   ├── basemap.json         # country path strings
│   ├── eclipses.json        # solar eclipse paths 2026-2030
│   └── showers.go           # IMO peak dates, radiants, ZHR
└── cmd/{buildbasemap,buildeclipses}/  # one-off generators
```

Go, standard library only, plus SGP4 for the ISS at M7. The committed JSON is embedded
with `go:embed`, so a build needs no files beside the binary. The projection is four lines
of arithmetic and the SVG is plain string templating. No d3, no headless browser, no geo
stack.

### Degradation

Every fetch is wrapped: timeout, one retry, and on failure the layer drops out, a warning
is logged, and the build still succeeds with a shorter legend. A broken upstream must never
leave a broken image on the profile. `--offline` forces every source to fail, for testing.

Launch Library needs more than that, because its anonymous ceiling is about fifteen
requests an hour per address and a hosted runner shares one with everybody else on it — a
429 there is the normal case, not the outage. So the feed has four rungs, tried in order:

1. The live endpoint.
2. `lldev.thespacedevs.com`, the same feed off a cache, with no such ceiling. It lags:
   at the time of writing it carried 8 drawable flights against the live feed's 14.
3. The last good response, kept in the workflow's `actions/cache` between runs.
4. `internal/sources/seed/launches.json`, committed and embedded, for the run that finds
   a cold cache. Dated by `seedTaken` rather than by its file, since a checkout rewrites
   every mtime, and refused past the same 24 hours the cache is, because a committed feed
   cannot refresh itself and a day-old T-0 has usually slipped.

`--offline` skips all four, seed included: the flag exists to show the degraded map, and a
seeded launch layer is exactly what would hide it.

## Steps

- [x] M0. This file, committed.
- [x] M1. `cmd/buildbasemap`: Natural Earth 110m, Douglas-Peucker at ~0.35 degrees,
      coordinates rounded to 1 decimal, antimeridian split, out to `data/basemap.json`.
      Target 80 KB or under.
- [x] M2. `main.go` skeleton plus `internal/render/` producing a static SVG: starfield, graticule,
      countries, header, legend. Open it in a browser. This is the "does it look good" gate,
      fix the palette here rather than later.
- [x] M3. Terminator layer and the baked-clock helper `render.PhaseDelay`, reused by every
      later animation. `internal/astro` is covered by tests: the polygon is checked against
      solar elevation over a year of samples, and `-at` renders any instant for eyeballing.
- [x] M4. Launches: Launch Library 2.3.0, next 30 days, pad dots, next-launch ring and
      label, ticker lines. Cached under `-cache`, and all three degradation paths are
      verified: live, cache fallback on a dead network, and the layer dropping with no
      cache at all.
- [x] M5. Aurora: GFZ Kp, oval geometry, visibility sentence. Both ovals are dipole small
      circles around the geomagnetic poles, checked by test to hold their radius exactly.
      The SWPC OVATION probe moves to M9, since it can only be answered from a runner.
- [x] M6. `cmd/buildeclipses`: parse the NASA `SEpath` tables for solar eclipses
      2026-2030 into `data/eclipses.json`, then the band and umbra layer. Eight central
      eclipses, 48 KB. The umbra rides a CSS `offset-path`, confirmed in Chromium.
- [x] M7. ISS: Celestrak TLE, ground track for plus or minus one orbit, dot on a CSS
      `offset-path`. No SGP4 and no `wheretheiss.at`, see Decisions.
- [x] M8. Meteor showers from the static table, streak layer. The table is a Go slice in
      `data/showers.go` rather than `meteor_showers.json`: nothing generates it, so a file
      to unmarshal would only add a decode step and a way to get the shape wrong.
- [x] M9. `space-map.yml`: `*/30 * * * *`, `workflow_dispatch`, push on main filtered to
      `tools/space-map/**`. Pushes `dist/` to the `space` branch. The upstream cache rides
      `actions/cache` on a rolling key rather than the published branch, so the branch
      holds nothing but the SVG. The camo checks run in the job, and all three degradation
      paths were exercised locally. The SWPC probe logs its status code and cannot fail
      the run.  **Still unrun on a real runner: needs a `workflow_dispatch` after push.**
- [x] M10. README: new section above the snake, embedding
      `raw.githubusercontent.com/LqrsLT/LqrsLT/space/space-map.svg`, plus the static space
      paragraph and a note about the 60-day inactivity pause. **The paragraph is a draft in
      Claude's voice and wants rewriting in Lars's.** No `<picture>` pair, the map is
      dark-only by design.

## Decisions

- Separate `space` branch, not `output`. `crazy-max/ghaction-github-pages@v4` replaces the
  target branch with `build_dir`. Snake already pushes `dist/` to `output`, so a second
  workflow doing the same would clobber the snake SVGs on every run and vice versa. A
  separate branch is one line and zero coupling.
- Dark-only SVG, no light variant. Space is dark. A light-themed starfield looks like a
  mistake. One file, no `<picture>` pair.
- CSS keyframes only. No SMIL, no `<script>`. GitHub strips scripts and proxies images
  through camo, and snk proves CSS animation inside `<style>` survives that path. Motion
  along a path uses CSS `offset-path`, not `<animateMotion>`.
- The shadow band is dropped where the two limits diverge by more than 25 degrees of
  longitude, which happens near a pole. The shadow is a couple of hundred kilometres wide,
  but equirectangular makes that most of a parallel up there, and the fill ends up claiming
  a continent. The centre line is still drawn the whole way.
- Eclipse paths precomputed and committed. A handful of solar eclipses per year, geometry
  fixed centuries ahead. Scraping NASA every 30 minutes would be pointless traffic against
  a page that never changes.
- The oval is drawn all the way round, including the daylit half, the way SWPC's own
  maps draw it. Clipping it to the night side would be truer, but the night side is a CSS
  animation, so the clip would have to move with it. Not worth the machinery.
- Kp-derived oval as the primary aurora layer, OVATION as optional enrichment. Verified
  reachable beats prettier but blocked. The oval is also cleaner to draw than a 65k-point
  probability grid.
- No title bar, no starfield, no "generated at" stamp. A map of the Earth needs no caption,
  and stars behind a sea with no fill read as holes in the planet rather than as space. The
  stamp had to go for a different reason: it looks like a clock but cannot tick, since CSS
  cannot count. Everything that stays on the canvas is either the Earth or live. The sun
  marker stays, it is the subsolar point rather than decoration.
- Absolute launch times inside the SVG, relative ones only in README text. SVG cannot count
  down without JS, and a baked "T-3h" string is a lie forty minutes later.
- Kepler with the J2 drift terms instead of SGP4, and no `wheretheiss.at` fallback.
  Against a live position fix taken fourteen hours after the element epoch, the simple
  propagator landed 10 km out, which is a quarter of a pixel here. A dependency and two
  thousand lines of someone else's orbital mechanics buy nothing at this scale, and the
  test that measured it is committed so the claim stays honest. The second source went
  with it: a cached element set is good for days and already covers Celestrak being down,
  which is more than a live point fix with no track would give.
- Actions over a hosted renderer. A Cloudflare Worker rendering on request would be truly
  live, but it adds a deploy, a domain and a service to keep alive for a profile
  decoration. This matches the snake pattern and is free on public repos.
  **Reversed 2026-11-19:** the cron ran a median 5 h apart, so the map loaded hours behind.
  The map is now drawn per request on Vercel, see `../live-render/PLAN.md`.

## Verification

```bash
# local build, then look at it
cd tools/space-map && go run . -out dist && xdg-open dist/space-map.svg

# the sky geometry, and any instant on demand
go test ./... && go run . -out dist -at 2026-07-30T00:00:00Z

# every source down, must still emit a valid SVG
go run . -out dist -offline

# no scripts, no external references, camo blocks them and GitHub strips them
grep -c '<script' dist/space-map.svg          # expect 0
grep -oE 'https?://[^"]+' dist/space-map.svg  # expect no hits
du -h dist/space-map.svg                      # target under 250 KB
```

End to end: run the workflow with `workflow_dispatch`, confirm the `space` branch updates,
then load `github.com/LqrsLT` and check the animation actually plays through camo. That is
the only test that counts, camo is the one hop that can break it. Check again an hour later
to confirm the baked clock kept the terminator moving without a rebuild.

## Open questions

- Does an Actions runner get past the SWPC bot wall? Decided at M5 from a logged status code.
- Cron frequency versus commit noise. `*/30` is about 48 commits a day on the `space`
  branch. If that gets annoying, force-push the branch with a single rolling commit instead.
- GitHub disables scheduled workflows after 60 days of repo inactivity, and bot commits do
  not count as activity. If the profile goes quiet the map silently freezes. Worth a note in
  the README section, or a monthly manual `workflow_dispatch`.

## Parked for later

Discussed and declined for v1, kept so the thinking is not lost: moon phase disc, Kp storm
gauge with a needle, deep-space ticker (Voyager 1 and 2 distance, next near-Earth asteroid
pass, latest solar flare class), APOD image of the day, comet visibility, Starlink train
passes, and lunar eclipses. That last one is nearly free once the terminator layer exists,
since visibility is just the night hemisphere.
