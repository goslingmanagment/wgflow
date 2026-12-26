# wgflow

WireGuard flow, DNS, and TLS SNI logger.

`wgflow` watches a WireGuard interface, maps packets back to clients from
`wg0.conf`, and writes JSONL logs for traffic flows, DNS queries, and TLS SNI
metadata.

## Commands

```sh
wgflow serve --iface wg0 --wg-config /etc/wireguard/wg0.conf --log-dir /var/log/wgflow --rollup-retention 31d --rollup-detail-retention 7d
wgflow top --since 5m --client diana-iphone --log-dir /var/log/wgflow
wgflow report --since 24h --log-dir /var/log/wgflow
wgflow rollup-import --since 24h
wgflow rollup-prune --keep 31d --detail-keep 7d
wgflow stats --log-dir /var/log/wgflow --json
wgflow web --listen 127.0.0.1:8080 --log-dir /var/log/wgflow --rollup /var/lib/wgflow/rollup.db
```

## Service

The included `wgflow.service` runs:

```sh
/usr/local/bin/wgflow serve --iface wg0 --wg-config /etc/wireguard/wg0.conf --log-dir /var/log/wgflow --rollup /var/lib/wgflow/rollup.db --flush 30s --rollup-retention 31d --rollup-detail-retention 7d
```

One daemon can capture additional WireGuard interfaces, including an interface
inside a Docker network namespace. Each extra source has its own peer config
and VPN CIDRs but shares the same logs and rollup writer:

```sh
pid=$(docker inspect -f '{{.State.Pid}}' wg-easy)
wgflow serve \
  --iface wg0 \
  --wg-config /etc/wireguard/wg0.conf \
  --extra-source "name=wg-easy,iface=wg0,wg-config=/opt/wg-easy/etc-wireguard/wg0.conf,cidrs=10.8.0.0/24|fdcc:ad94:bacf:61a4::/64,netns=/proc/$pid/ns/net"
```

When WireGuard runs only inside a container (for example AmneziaWG in
`wg-easy`), point the primary source at the container's namespace with
`--netns` instead of adding an extra source:

```sh
pid=$(docker inspect -f '{{.State.Pid}}' awg-easy)
wgflow serve --iface wg0 --netns /proc/$pid/ns/net \
  --wg-config /var/lib/docker/volumes/awg-easy_etc_wireguard/_data/wg0.conf \
  --vpn-cidr 10.77.77.0/24
```

Opening a socket in another network namespace requires `CAP_SYS_ADMIN` during
startup in addition to the capture service's existing `CAP_NET_RAW` and
`CAP_NET_ADMIN`. A capability-sandboxed service that opens another process's
`/proc/<pid>/ns/net` also needs `CAP_SYS_PTRACE`. The namespace path is
monitored; if the container is recreated, `wgflow` exits so its service manager
can restart it with the new container PID.

Install example:

```sh
go build -o wgflow .
sudo install -m 0755 wgflow /usr/local/bin/wgflow
sudo install -m 0644 wgflow.service /etc/systemd/system/wgflow.service
sudo install -m 0644 wgflow-web.service /etc/systemd/system/wgflow-web.service
sudo install -m 0644 wgflow.logrotate /etc/logrotate.d/wgflow
sudo systemctl daemon-reload
sudo systemctl enable --now wgflow
sudo systemctl enable --now wgflow-web
```

`wgflow.logrotate` rotates the logs daily by rename and keeps yesterday's file
uncompressed (`<log>.1`). `wgflow serve` reopens a renamed log before its next
flush, and the panel reads `<log>.1` too, so a 24h window keeps the hours before
the rotation. Order matters when upgrading a host that still has the old
`copytruncate` config: an older `wgflow serve` keeps writing into the renamed
file, so restart `wgflow` on the new binary first, then install this config.

The web UI is embedded in the binary (`webui/dist` is committed), so `go build`
alone produces a self-contained binary — Node is only needed to rebuild the UI.

Rollup retention is tiered. Compact per-client/category summaries retain the
30-day report window (`--rollup-retention 31d`), while the much larger
per-target detail bucket can use a shorter window (`--rollup-detail-retention
7d`). If the detail flag is omitted it inherits `--rollup-retention`, preserving
the original single-window behavior. Pruning releases bbolt pages for reuse but
does not shrink the database file; offline compaction is a separate operation.
Detail-backed web endpoints are capped at seven days; 30-day reports use the
compact summary tier and remain complete.

## Web panel

`wgflow web` serves a single-page dashboard over a read-only JSON API built from
the same rollup DB and JSONL logs. It covers clients (who is doing what, live, in
5–30 minute windows and across the day), traffic, categories, DNS, TLS/SNI sites,
reports, and daemon health. The UI is a Svelte app embedded into the binary with
`go:embed`, so deployment stays a single binary.

Build the UI first, then the binary embeds it:

```sh
cd webui && pnpm install && pnpm build && cd ..
go build -o wgflow .
wgflow web --listen 127.0.0.1:8080 --log-dir /var/log/wgflow --rollup /var/lib/wgflow/rollup.db
```

For UI development, run the backend and the Vite dev server in parallel — Vite
proxies `/api` to the backend on `127.0.0.1:8080`:

```sh
wgflow web --listen 127.0.0.1:8080 &
pnpm --dir webui dev
```

The panel is read-only. Listening on a non-loopback address **requires** a
password — without one the server refuses to start (override with
`--allow-no-auth` if you really know what you are doing):

```sh
WGFLOW_WEB_PASSWORD='change-me' wgflow web --listen :8080
```

Opening the panel shows a password-only login page. A successful login creates
an HttpOnly, signed cookie for one year; it is renewed while the panel is used,
survives `wgflow` restarts, and is invalidated when the password changes.
Pre-emptive Basic Auth remains accepted for existing scripts, but the server no
longer sends a browser Basic Auth challenge.

To share one login between panels on sibling hostnames, use the same password on
both servers and set their common parent cookie domain:

```sh
WGFLOW_WEB_PASSWORD='change-me' \
WGFLOW_WEB_COOKIE_DOMAIN='.vpn.example.com' \
wgflow web --listen :8080
```

Browser security does not allow sharing cookies between unrelated domains or
different IP addresses; those require one login per server, after which each
login remains saved.

### Several servers in one panel

Each VPS keeps its own logger and `wgflow web`. One of the panels can list the
others and show any of them through a server switcher in the header:

```sh
WGFLOW_WEB_PASSWORD='change-me' \
wgflow web --listen :8080 --name nl3 \
  --remote vpn=http://192.0.2.10:8080 --remote backup=http://198.51.100.7:8080
```

The panel proxies only the read-only API of the selected server
(`/s/<name>/api/…`); the UI always comes from the panel itself, and logs never
leave the server that captured them. It logs in to each remote with
`WGFLOW_REMOTE_PASSWORD_<NAME>` (name upper-cased, dashes as underscores), then
`WGFLOW_REMOTE_PASSWORD`, then its own password, so the usual "same password
everywhere" needs no extra setting. The browser's cookies are not forwarded and
the remotes' session cookies are dropped. A remote that is unreachable or
rejects the password shows as an error on its pages, not as a login prompt.

The Clients and Activity pages have their own filters. With several servers Clients
shows every server's devices on one board, each tagged with its server (people
are merged across servers by name, case-insensitively). A server that does not
answer (or is still loading) is reported above the board while the rest show;
each server loads on its own, and one that fails a refresh keeps its last rows
with their time. Device links carry the server (`#/clients/<name>/<server>`),
so back/forward, a new tab or a bookmark opens that server's device even when
another server has a device of the same name.

Select a server card to filter the board, or open `#/clients?server=backup`.
Select the card again to return to all servers. Cards use the same per-server
responses as the client rows. The total and graph cover the chosen window.
The last traffic time comes from the newest retained minute, even outside
that window. A fresh capture heartbeat means the logger is reporting.
Peer connectivity requires a separate check. A failed refresh or expired heartbeat
invalidates cached activity verdicts. Changing the window clears the old rows.

Open **Активность** (`#/activity` or `#/activity?server=backup`) for a 5, 15
or 30 minute view. Filter by
server, name, device or one of each profile's top five services. The row chart,
volume and last minute refer to the first service shown. Select a row to compare
profiles, switch services and inspect a minute. A configured `device_kind` of
`router` (also inferred for Keenetic) keeps a shared network separate from people.
Names group VPN profiles. They do not identify the person at the keyboard.

For these windows, the clients, snapshot and detail APIs expose
`verdict.activity`. The web process matches a named rollup target to an existing
TLS/QUIC name or HTTP Host on the same peer, transport and port, at or before
the traffic minute. For established connections it checks up to 30 minutes
back from the end of the window. Only the selected minute buckets contribute
bytes. The most recent handshake alone cannot identify the largest transfer.
Unmatched bytes stay separate, including bare IPs. Resolver ports identify DNS.

An application needs at least 16 KiB in two minutes or 100 KiB total with at
least one 16 KiB minute. Recent substantial transfers take priority over old
ones. Notifications, analytics, updates and sync are background candidates.
Shared edges, ambiguous services and small requests remain uncertain. Missing
capture data is marked separately from silence. Longer windows use aggregate
traffic only. No additional logs are collected.

Use `server_labels` in the panel's `--clients-config` to give the local and
remote servers readable names. Labels do not change links or credentials.

```yaml
server_labels:
  nl3: Office
  backup: Secondary site
```

A host without its own logger can serve just the switcher: add `--panel-only`
(the local server is then left out of the list; `--log-dir`/`--rollup` are not
read). Put it behind a TLS reverse proxy (`proxy_buffering off` for the
`…/api/stats/stream` locations) and listen on 127.0.0.1.

Keep the remotes on the same wgflow version as the panel (or newer): the UI
calls their API directly. For remote links, use HTTPS with a trusted
certificate or an authenticated SSH tunnel to a loopback-only listener.
An IP allowlist alone does not encrypt the password or responses.

The password and session cookie travel in cleartext when the panel itself is
plain HTTP. Keep it reachable only over WireGuard, an SSH tunnel, or a
TLS-terminating reverse proxy; do not expose the bare port to the internet.

Day buckets and minute timelines are aggregated in the timezone given by
`--tz` (default `Europe/Moscow`). The UI currently formats times as MSK, so if
you change `--tz`, expect the displayed clock labels to stay in MSK.

Bare-IP targets (nested tunnels, QUIC without SNI) are attributed to their
network owner via a small builtin prefix table. To name networks the table
does not know, point `--asn-db` at any MaxMind-format ASN database — the free
db-ip ASN Lite works without registration (CC-BY): download
`dbip-asn-lite-YYYY-MM.mmdb.gz` from <https://download.db-ip.com/free/>,
gunzip it, and pass the path:

```sh
wgflow web --listen 127.0.0.1:8080 --asn-db /var/lib/wgflow/dbip-asn-lite.mmdb
```

The database is consulted only after the builtin table misses, only in the web
layer (never on the capture path). A missing or corrupt file logs a warning
and the panel runs without it.

### Service, role and direction

Every traffic row carries three labels next to its category:

- `service` — who is on the other end: a label from a builtin rules table
  (`AppLovin`, `App Store`, `Instagram/Facebook`) or, by default, the
  registrable domain (`upload.picsart.com` becomes `picsart.com`). A bare IP
  gets no service — an unnamed target never has a name invented for it.
- `role` — what kind of endpoint it is: `ads`, `telemetry`, `push`, `cdn`,
  `media`, `sync`, `update`, `system`, `proxy` or `dns`, and empty wherever the hostname is
  ambiguous (`graph.facebook.com` is both an app and an SDK, so it gets none).
- `direction` — `upload` when the client sent at least three times what it
  received, `download` for the mirror case, empty for balanced or small flows.

Ad and telemetry hosts also get the `ads` category, so one app with an ad
mediation stack no longer spreads itself across `cloudflare`, `google` and
`other`. On a client page two or more such rows collapse into a single
`ads/telemetry` row (with `members` and `member_names`), so an ad swarm cannot
push the apps the person actually used out of the table; the totals, the
category donut and the verdict keep the unfolded numbers. SDK host counts
remain available in the evidence. They do not establish foreground use.

Service and role are computed when a page is rendered, not when traffic is
captured, so correcting a rule re-labels the history that is still retained. The
category is the exception: it is frozen into the rollup key at capture time.
Extend or correct the table from `clients.yaml`:

```yaml
services:
  "picsart.com":
    service: Picsart
  "ads.example.net":
    role: ads
    category: ads
  "applovin.com": {}        # an empty mapping drops a builtin rule
```

Keys are hostname suffixes: a key matches the apex and every label beneath it,
and the longest suffix wins.

## Development

`go test ./...` runs the unit suite. The packet, DNS, TLS and QUIC parsers all
take untrusted bytes, so they carry fuzz targets — exercise one with e.g.:

```sh
go test -fuzz=FuzzParsePacket -fuzztime=30s
```

For the UI, `pnpm --dir webui check` runs svelte-check alongside the build.

## Logs

Default runtime paths:

- `/var/log/wgflow/flows.jsonl`
- `/var/log/wgflow/dns.jsonl`
- `/var/log/wgflow/tls.jsonl`
- `/var/log/wgflow/stats.json`
- `/var/lib/wgflow/rollup.db`

The logger records network metadata only. It does not decrypt traffic contents.
