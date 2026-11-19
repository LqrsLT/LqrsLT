# Running the space map on the Pi

The profile embeds `https://space.larstokkie.com/`. GitHub's camo fetches it on every
view, Cloudflare carries it down the tunnel to the Pi 5, and the `space` container draws
the map for that instant. Feeds are refreshed every 10 minutes in the background, so a
view never waits on upstream.

```
camo → Cloudflare → cloudflared container → http://space:59453
```

The container sits on cloudflared's Docker network and publishes no ports, the same way
the other tunnel services are reached by name.

## Install

On the Pi:

```bash
git clone https://github.com/LqrsLT/LqrsLT.git
cd LqrsLT/tools/space-map/deploy

# the network cloudflared is on, which this container has to join
docker inspect cloudflared -f '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}'
echo "TUNNEL_NETWORK=<that network>" > .env

docker compose up -d --build
docker compose logs -f
```

Swap `cloudflared` in the inspect line for whatever that container is called. The first
view can land before the first refresh finishes, and Launch Library has taken 26 s to
answer, so give it half a minute after a start.

Check it from inside the network (the image has no shell, so curl comes along for the ride):

```bash
docker run --rm --network <that network> curlimages/curl -sI http://space:59453/
```

Want: `200`, `image/svg+xml`, `no-store`.

## Put it on space.larstokkie.com

Cloudflare dashboard, Zero Trust → Networks → Tunnels, the existing tunnel → Public
hostnames → Add: subdomain `space`, domain `larstokkie.com`, service `HTTP`, URL
`space:59453`.

## Check it from outside

```bash
curl -sI https://space.larstokkie.com/ | grep -iE '^http|content-type|cache-control|cf-cache-status'
```

Want: `200`, `image/svg+xml`, `no-store`, and `cf-cache-status` of `DYNAMIC` or `BYPASS`.
A `HIT` means Cloudflare is keeping a copy, and the map is stale again.

**Bot Fight Mode must be off** (Security → Bots). Camo is a bot, and Bot Fight Mode answers
it with a challenge page, which the profile shows as a broken image. WAF skip rules cannot
exempt one hostname from it, so it is all or nothing for the zone.

Then load github.com/LqrsLT and check the night side against the real time.

## Update

```bash
git pull && docker compose up -d --build
```

The cache lives in the `space-map_cache` volume and survives a rebuild.
