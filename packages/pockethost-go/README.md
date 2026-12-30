# pockethost-go

PocketHost's own build, on top of **PocketOne** ([pockethost/pocketone](https://github.com/pockethost/pocketone),
public): PocketBase plus generic extensions under `ext/`. PocketHost uses `ext/config` (`pocketone.yaml` + a private
`.env`), `ext/host` (the multi-instance host), the runtime providers `ext/pocker` (in-process, sandboxed by
`ext/sandbox`) and `ext/docker` (one container per instance), `ext/firewall` and `ext/edge` (forwarding between edges).

One binary, `pockethost`: the whole `pocketone` binary (`serve`, `link`, `login`, `deploy`, `dev`, `clone`, `pull`,
`logs`, `upgrade` and the rest, from `pocketone.dev/examples/pocketone/binary`), so PocketHost users install only
this, plus PocketHost's server commands, which most users never run (`docker` replaces PocketOne's own):

| Command | What it runs |
|---|---|
| `pockethost edge serve --config pocketone.yaml --env-file .env` | an edge: firewall, instances (pocker or docker), deploy API, webhooks, vacuum |
| `pockethost docker seed --config pocketone.yaml --env-file .env` | downloads the releases the mothership lists that this docker edge doesn't have yet |
| `pockethost mothership serve\|migrate\|superuser\|version\|hooks export` | the mothership (hooks, migrations and admin add-on embedded) |
| `pockethost mothership versions list\|update [minor ...]` | the PocketBase versions sfo-2's Docker instances run (see Versions) |
| `pockethost --version` (or `-v`) | prints this release and the PocketOne and PocketBase it's built on; reads no config, so it works on an edge from any shell |

It also has the customer commands that manage instances: `list`, `show`, `secrets`, `power`, `rename`, `domain`, `webhooks`,
`create` and `delete` (`cmd/pockethost/instance_client.go`, `instance_cmd.go`, `instance_secrets_cmd.go`). They call the
mothership's instance routes, the same ones the dashboard uses, with a PocketHost API token. They refuse a login that
belongs to the instance itself (a superuser's), and never send it to the mothership. `PH_MOTHERSHIP_URL` points them at
another mothership for testing. Customer docs: `/docs/cli`.

This package adds what PocketHost needs to run a business on PocketOne, as Go code that **imports** PocketOne (not a
fork). The Node packages next to it retire as this binary replaces them. When a feature here needs a new hook in
PocketOne, the hook goes into PocketOne generically.

## PocketOne dependency

`go.mod` requires PocketBase's module path and replaces it with PocketOne (which keeps PocketBase's module path so its
upstream merges stay easy), and requires the PocketOne extension modules it uses (`github.com/pockethost/pocketone/ext/*`).
Move every one of them, and `pocketone.dev/examples/pocketone` (the stock binary), to the same PocketOne commit:

```sh
go get $(grep -o 'pocketone.dev/[a-z/-]*' go.mod | grep / | sort -u | sed 's/$/@<commit>/')
go mod edit -replace ganigeorgiev.com/pocketbase/pocketbase=pocketone.dev@$(go list -m -f '{{.Version}}' pocketone.dev@<commit>)
go mod tidy
```

## An edge: `pocketone.yaml`

Each plugin owns its section. Secrets stay in the `.env` beside the config (`$VAR` references); instances never see
it.

```yaml
server:
  https: ":443"
  http: ":80"                       # redirects to https
  plain: [":8080"]                  # WireGuard: other edges forward here (internal_url)
  tls: { cert: /etc/pockethost-origin/cert.pem, key: /etc/pockethost-origin/key.pem }

multisite: {}                       # this is a multisite host; the runtime is pocker, or docker with a docker section

pocker:
  root: /root/.pockethost/data/instances

# docker:                           # instead of pocker: run each instance in a container
#   socket: /var/run/docker.sock
#   image: alpine:3.20              # base image; the instance's release binary is mounted in
#   binaries: /root/.pockethost/pocketbase   # release cache (pockethost docker seed)
#   root: /root/.pockethost/data/instances
#   idle_ttl: 1m
#   max_concurrent_starts: 10

firewall:
  allow_cidrs: [10.88.0.0/24, 173.245.48.0/20, ...]   # WireGuard + Cloudflare; loopback is added
  trusted_proxies: [10.88.0.0/24]
  trusted_clients: [...]            # customer proxies with the trusted rate limits on every instance

pockethost:
  edge: { id: lax-1, region: lax, internal_url: "http://10.88.0.5:8080" }
  apex: pockethost.io
  app_url: https://pockethost.io
  mothership: { url: "http://10.88.0.10:8090", email: $MOTHERSHIP_ADMIN_USERNAME, password: $MOTHERSHIP_ADMIN_PASSWORD }
  backup_token_secret: $PH_SECRET
  vacuum_cron: "0 11 * * *"
  discord_health_url: $DISCORD_HEALTH_CHANNEL_URL   # the nightly vacuum's summary
  # disable_webhooks: true          # instances' scheduled webhooks off on this edge
```

**Runtimes.** `pocker` serves every instance in-process and ignores instance versions (every instance runs this
binary's PocketOne). `docker` runs each instance in its own container on the release its `version` picks (`0.36.*`
or `pb:0.36.*` = upstream PocketBase, `p1:0.0.*` = PocketOne); switching provider is one line, with the edge drained
and its containers stopped first. Both restart an instance when its `pb_hooks` change (as PocketBase's own hooks
watch does); migrations run when an instance starts.

**Versions.** Owners don't choose a PocketBase version: pocker edges run the one their PocketOne build pins. Only
docker edges (sfo-2, until Feb 6, 2027) use an instance's `version`, from the mothership's `pocketbase_versions`
setting: each entry is a range (`0.36.*`) with its current patch, pinned to downloads and sha256 checksums. Only the
mothership writes it, by hand with `pockethost mothership versions update`. Docker edges read it every 30 s (keeping
the last list if the mothership is unreachable) and download what they don't have; `pockethost docker seed` fills a
new edge's cache. New instances and copies are recorded with the newest range on the list.

**X-Powered-By** names what served the request: `Pocker <PocketOne version>` on a pocker edge; on a docker edge the
instance's own server (`PocketOne 0.0.2`), or `PocketBase 0.36.9` for upstream releases, which send none. Forwarded
responses keep the serving edge's value.

How records map (`edge/mapping.go`): hosts are `<subdomain>.<apex>`, `<id>.<apex>` and the custom domain;
`secrets` minus `PH_CORS_ORIGINS` (→ `access.cors_origins`) and `PB_ENCRYPTION_KEY` (→ `encryption_key`), plus the
non-secret `PH_APP_NAME`, `PH_INSTANCE_URL`, `PH_APEX_DOMAIN` the Node edge always set; the owner's `trusted_ips` →
the instance's trusted IPs; operator `firewall` → rate limits; `syncAdmin` → the owner as superuser; `version` → the
runtime's release; blocked in the Node edge's order: other edge 421, owner/instance suspension 403, unpaid 402,
powered off 503, unverified 403.

## Deploy API

Deploys run on PocketOne's deploy API ([`ext/deploy`](https://pocketone.dev/docs/extensions/deploy)), served as the
`deploy/v1` contract at `/api/_c/deploy/v1/` for every instance the edge runs (check, blobs, commit, files, and `tree`
for `pocketone dev`), so `pocketone deploy`, `dev` and `pull` work against PocketHost. It works on the files the
runtime provides (`instance.fs/v1`). Deploys are not recorded. `edge.DeployBackend` (`edge/deploy.go`) tells it which
instance a host names (from the mirror) and who a request acts as: the instance owner's PocketHost API token, checked
with the mothership's `api-tokens.verify/v1`, or the user's own `auth-refresh` for a dashboard login, cached 30 s. A
token's `instances` / `instances:read` scopes (optionally `=<instance id>`) decide what it may do. On pocker edges it
also takes the instance's own API tokens, the ones `pocketone login` and `clone` get by signing in to the instance:
checked with the instance (`instance.tokens/v1` on the host scope), only its superusers' count, with a single app's
deploy scopes (none or `deploy`: read and write; `deploy:read`: read). On every edge it takes the instance's
superusers' own logins (what `pocketone link` gets with a superuser's email and password, or an impersonate token
passed with `--token`), checked by the runtime's `SuperuserAuth` (docker asks the container, pocker checks the
instance's own database in-process; `edge/instance_superusers.go`, cached 30 s per client address): read and write.
That works with the instance's `api-tokens` and `oauth-server` off. The check comes after the firewall, rate limits
and the blocked answer, and the instance's superuser IPs setting applies on pocker edges. A sleeping instance starts
for it; on pocker edges only for an unexpired token that says it's a superuser's. Requests for an instance on another
edge are forwarded there.

On pocker edges, `remote/v1` at `/api/_c/remote/v1/` adds whoami, status, restart and logs from pocker's Manager (docker
edges get docker's). It takes the same token or login (`DeployBackend.ContractAuth`): an `instances` token may
restart, an `instances:read` token may read; an instance token likewise by its deploy scope. `pocketone login
<instance URL>` signs in to the instance: in the browser when the instance offers it (pocker edges, `oauth-server`
on), else with a superuser's email and password, or paste a superuser's token or a PocketHost token.

Tests: `go test ./edge/ -run 'Deploy|DashboardLogs|InstanceTokens|InstanceSuperusers|BearerToken'`.

## Firewall, webhooks, vacuum

One process replaces both Node jobs (`firewall` + `edge-daemon`).

- **Firewall** (ext/firewall, PocketHost defaults in `edge/section.go`): rate-limit headers keep the Node names
  (`X-PocketHost-RateLimit-*`); a trusted client (the `firewall.trusted_clients` list or the owner's Trusted IPs) may
  name each end user in `X-PocketHost-Client-IP` or `X-Client-IP`, and that user gets their own bucket.
  `/api/firewall/health` answers before the peer check (the LB monitor): 503 `starting` until the instance list has loaded, then 200.
  Instances on other edges are `Remote` in Pocker: this edge's peer check, rate limits and CORS apply, then
  `Source.Forward` proxies to the owner edge's `internal_url` with `X-Ph-Forwarded-By`; a request that already has it
  gets 421 (no second hop). Owner healthy in the edges list the mothership streams (heartbeat within 30 s) or answering its health check → forward;
  connect failures mark it suspect and GET/HEAD/OPTIONS are held and retried while it stays alive; otherwise 503.
  Dropped from the Node firewall: the `x-pockethost-secret` allowlist bypass, `/api/_private/reset` (pm2 restart), the
  daemon grace (one process now).
- **Webhooks** (`edge/schedules.go`): each instance's `webhooks` (UTC cron, minute resolution; 6-field expressions
  drop the seconds) fire in-process through the Manager with the backup token, 30 min timeout, 50 at a time; the
  result goes to `lastFired`; a missed run fires once at start. `pockethost.disable_webhooks` turns them off.
- **Vacuum** (`edge/vacuum.go`, `pockethost.vacuum_cron`, default `0 3 * * *` UTC): `data.db`/`logs.db` of this edge's instances
  with `autoVacuum` on are checked read-only; one with ≥10% or ≥64 MiB free pages (up to 1 GiB) is compacted with
  `VACUUM INTO` while `WithInstanceStopped` holds its requests, swapped in after `quick_check`, and the instance is
  started again if it was running. Summary to `pockethost.discord_health_url` when set. No lock API: nothing outside the
  process opens the files.

## Build

Go 1.27 (on sfo-2: `PATH=/root/sdk/go1.27.0/bin:$PATH GOTOOLCHAIN=local`), from this folder:

```sh
CGO_ENABLED=0 go build -trimpath -o pockethost ./cmd/pockethost
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o pockethost ./cmd/pockethost   # for the servers
```

### The Fleet pages in Superdash

Superdash, PocketOne's second dashboard, is in every app. On the mothership its sidebar also has **Fleet**: sign in at
`/_/login`, as a superuser. Each of its tabs is an extension that `mothershipSet` adds (`cmd/pockethost/mothership.go`):

| Tab | Extension | Its data |
|---|---|---|
| Map, `/_/fleet-map` | PocketOne's `ext/fleet-map` | `edge.traffic/v1`, which the edges report to |
| Platform, `/_/platform` | [`live/platform`](live/platform/) | record hooks, and a count every minute |
| Stats, `/_/platform-stats` | [`live/stats`](live/stats/) | the `stats` view, every minute |

To add a tab, write an extension with its page in a `superdash/` folder and add it to `mothershipSet`. The folder's
`+superdash.ts` puts it in the sidebar: `heading: 'Fleet'` makes it a tab of this item, and `order` says where.

For numbers that change while the page is open, the extension makes a `live.NewTopic(app, name)` and calls its `Send`.
The page loads `/live/live.js` and calls `live.follow({ [name]: (value) => { ... } })`. Topics are for superusers.

### The Live page in PocketBase's dashboard

The page these replace is still in PocketBase's dashboard, at `/_/#/live`. Its map has samples of its own: while it's
open, or the public activity feed is, the mothership tells the edges (in its heartbeat answer) to send
`POST /api/edge/live` every second, and relays each batch on the `mothership/live/requests` topic without storing it
(`edge/live.go`, `cmd/pockethost/mothership_live_requests.go`).

`packages/server/src/mothership-app/pb_admin_ext/live/` (copied into `mothershipapp/app/` by `pnpm sync:mothership-embed`) is static JS and CSS. To work on it against the running mothership without a
build or deploy:

```sh
node scripts/live-dev-proxy.mjs   # http://127.0.0.1:8099/_/#/live; PORT, UPSTREAM, LIVE_DIR override
```

It serves the local `live/` files and passes everything else to `UPSTREAM` (default `https://mothership.pockethost.io`).
Sign in with a superuser of that mothership; anything the page writes goes there.

`FAKE_LIVE=1` makes the proxy inject made-up batches into the realtime stream, for working on the animation against a mothership or edges that don't send them yet.

### The public activity feed

`GET /api/fleet/activity/stream` (server-sent events, one a second) and `GET /api/fleet/activity` (a snapshot, cacheable
for 10 s) give anyone a view of the fleet's traffic with nothing private in it: how busy each edge is against its own
usual, which are offline, spurts, and roughly how much flows between edges. Steps, never counts
(`cmd/pockethost/mothership_activity.go`). Both answer 404 until a superuser turns on
**Settings → Extensions → Public activity feed**; turning it off closes every open stream within a few seconds. While someone has the
stream open, the edges send live samples, as for the Live page.

## Releases

`pockethost` has its own versions, starting at `v5.0.0-alpha.1` (above the npm `pockethost` CLI's 4.x, which it will
replace). `pockethost --version` prints this release and the PocketOne and PocketBase versions it's built on. Every
PocketOne release is followed by a PocketHost release that pins it, and PocketHost can release in between.

- [CHANGELOG.md](CHANGELOG.md): a line under `## Unreleased` for every user-visible change; its top says how to cut a
  release.
- `release/release.sh vX.Y.Z` (from the repo root) tags, pushes the tag and runs goreleaser
  ([release/goreleaser.yaml](release/goreleaser.yaml)), leaving a draft GitHub release with zips for Linux, macOS and Windows.
  `release/release.sh --snapshot` builds the same zips locally into `.builds/` without tagging.
- goreleaser also pushes `Formula/pockethost.rb` to
  [pockethost/homebrew-tap](https://github.com/pockethost/homebrew-tap) and `bucket/pockethost.json` to
  [pockethost/scoop-bucket](https://github.com/pockethost/scoop-bucket), even for a draft, so `brew install` and
  `scoop install` fail (404) until the draft is published. Publish soon after cutting.

## Rollout

Edges speak today's mothership protocol, so the mothership and sfo-2's Node edge never need to learn anything new;
compatibility is kept only with that Node edge until it reaches parity. Edges update one at a time with their load
balancer pool drained.
