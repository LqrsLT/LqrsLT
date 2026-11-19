# Running the space map on the Pi

The profile embeds `https://space.larstokkie.com/`. GitHub's camo fetches it on every
view, Cloudflare carries it down a tunnel to the Pi 5, and `space-map -listen` draws the
map for that instant. Feeds are refreshed every 10 minutes in the background, so a view
never waits on upstream.

```
camo → Cloudflare → cloudflared (Pi) → space-map on 127.0.0.1:8080
```

## Install the server

From the dev machine, in `tools/space-map`:

```bash
GOOS=linux GOARCH=arm64 go build -o space-map .
scp space-map deploy/space-map.service <pi>:
```

On the Pi:

```bash
sudo install -m 755 space-map /usr/local/bin/space-map
sudo install -m 644 space-map.service /etc/systemd/system/space-map.service
sudo systemctl daemon-reload
sudo systemctl enable --now space-map

curl -sI http://127.0.0.1:8080/      # 200, image/svg+xml, no-store
journalctl -u space-map -f           # one map's worth of log lines per view
```

The first view can land before the first refresh finishes. Launch Library has taken 26 s
to answer, so give it half a minute after a start.

## Put it on space.larstokkie.com

The domain's DNS is already on Cloudflare, so a tunnel needs no port forwarding and keeps
the home address private. In the Cloudflare dashboard, Zero Trust → Networks → Tunnels:

1. Create a tunnel, type Cloudflared, name it `pi`.
2. Choose Debian, arm64, and run the install command it shows on the Pi. That installs
   `cloudflared` as its own service, holding the tunnel token.
3. Add a public hostname: subdomain `space`, domain `larstokkie.com`, service `HTTP`,
   URL `localhost:8080`. Cloudflare creates the DNS record.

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

Rebuild, copy, `sudo install` the binary again, then `sudo systemctl restart space-map`.
The cache lives in `/var/cache/space-map` and survives the restart.
