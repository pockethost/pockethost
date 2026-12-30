# PocketHost changelog

Changes to the `pockethost` binary, newest first. `pockethost` is a PocketOne build with PocketHost's own commands;
each release says which [PocketOne](https://github.com/pockethost/pocketone) release (and so which PocketBase version)
it's built on. The two are always released together, each with its own version number.

## How this file is kept

- **Every commit to `main` with a user-visible change to `pockethost` adds its line under `## Unreleased` in the same
  commit:** a feature, a fix, a changed behavior or default, a removal, or a new PocketOne pin. Docs-only and internal
  changes don't need one.
- **Group lines under these headings, in this order, and leave out empty ones:**
  - **Upgrading:** what someone on the previous release must do, as steps. Required for anything breaking.
  - **Added**
  - **Changed**
  - **Fixed**
  - **PocketOne:** the PocketOne release this is built on, when it changes, with any PocketOne change that alters
    PocketHost's behavior.
- **One line per change.** GitHub shows every newline as a line break, so don't hard-wrap lines.
- **Cutting a release:**
  1. Rename `## Unreleased` to `## vX.Y.Z (YYYY-MM-DD)`, put a new empty `## Unreleased` above it, and commit.
  2. From the repo root, run `packages/pockethost-go/release/release.sh vX.Y.Z`. It tags, writes the notes and runs
     goreleaser, which leaves a draft GitHub release to publish.

## Unreleased

### Fixed

- The dashboard's live log view works for an instance whose `PH_CORS_ORIGINS` leaves out `https://pockethost.io`, whichever edge the visitor enters at. It stayed empty when that wasn't the edge that runs the instance.

## v5.0.0-alpha.18 (2026-12-30)

### Added

- `pockethost secrets list`, `secrets set` and `secrets unset` manage an instance's secrets. `set` asks for the value without showing it or reads it from stdin, and leaves the other secrets as they are. A running instance restarts with the change. Values are never printed.
- `pockethost list` shows the name, power, version and address of every instance your token reaches (`--json` for scripts).
- `pockethost show` prints an instance's power, addresses, version, settings, webhooks and the names of its secrets (`--json` for scripts).
- `pockethost power on|off` powers an instance on or off (`--wait` waits until it has stopped).
- `pockethost rename <new-name>` changes an instance's name, and updates the project's remotes and your saved token to the new address.
- `pockethost domain set|clear` and `pockethost webhooks list|add|rm` change an instance's custom domain and webhooks.
- `pockethost create [name]` and `pockethost delete <remote>` create and delete instances.
- These commands need a PocketHost API token, saved with `pockethost login --token-stdin` or in `POCKETHOST_TOKEN`. A token limited to some instances works only on those (`create` needs one for all instances).

### Changed

- New logins are saved in `~/.config/pockethost`. If yours are already in `~/.config/pocketone`, `pockethost` keeps using that folder.

### Fixed

- Messages that name a command to run say `pockethost`, as in `pockethost link <url>`. They said `pocketone`.
- Mothership: a read-only API token gets the names of an instance's secrets and no longer their values, and can't filter or sort by them.

## v5.0.0-alpha.17 (2026-12-30)

### Upgrading

- If an auth collection has a field named `tokenKeyChanged`, rename it before you upgrade. PocketBase now uses that name.

### PocketOne

- Built on PocketOne v0.0.1-alpha.20, with PocketBase v0.44.0.
- When a change to a user ends their earlier sign-ins, such as a new password, the API's answer includes `tokenKeyChanged: true`.
- If a collection saves usernames from Google or Microsoft sign-in, new users get one made from their name, such as `johndoe`.
- PocketBase's all-in-one OAuth2 sign-in asks for confirmation when it was started from another site.
- Hooks have PocketBase's text helpers in `$inflector`, such as `$inflector.slugify(str, delimiter)`.

## v5.0.0-alpha.16 (2026-12-29)

### Upgrading

- If your hooks call `$app.cron().setTimezone(...)`, a hosted app now uses that time zone, so its cron jobs and automatic backups can run at a different hour. Check their times after the upgrade.
- If you ejected the `oauth` templates, add the **Go to** link (`{{.ReturnURL}}`) from the built-in `done.tpl` and `error.tpl` to your copies. Without it, those pages show the message only.

### Added

- The check that runs on a duplicated or moved instance also lists hook and migration files with syntax errors, which stop the app from starting.

### PocketOne

- Built on PocketOne v0.0.1-alpha.19.
- A hosted app starts when a hook file adds a console command with `$app.rootCmd.addCommand(...)`, or sets `event.installerFunc = null`. The command is ignored, since a hosted app has no command line.
- `$app.cron().setTimezone(...)` works in a hosted app.
- Billing: seven fixes. A refund with a negative amount is refused (it used to refund the full payment), and **Compare with the processors** also corrects the plan, price, dates, customer and email.
- LLM Search: eight fixes. Words in web pages are no longer split at a link or bold text, and headings such as `## C#` are read right. **Refresh** your sources to read them again.
- Superdash's test buttons, such as the S3 test and **Send test email**, show the result. They used to say "Not found".
- `pockethost check` lists hook and migration files with syntax errors.

## v5.0.0-alpha.15 (2026-12-27)

### Upgrading

- `pockethost remote` is gone. Drop the word `remote` and add `--remote`: `pockethost remote settings list` is `pockethost settings list --remote`. `logs` and `restart` need `--remote` too, and commands that delete data on a linked app need `--yes` in scripts.
- In `pocketone.yaml`, rename an `access` section to `scopes`. The app doesn't start until you do.
- If your hooks or API rules use `$apiTokens` or an `x_token_scope_` header, change them to `$scopes` and `@request.auth.scopes` ([steps](https://github.com/pocketonehq/pocketone/blob/main/ext/api-tokens/CHANGELOG.md)).
- The key-value store has no HTTP API any more: `/api/_c/kv/v1`, its MCP tools, its token scopes and the `onKv...` hooks are gone. To reach it from outside the app, add a route in `pb_hooks` that uses `$kv`.
- `$mcp.addEndpoint` with an empty `roles` throws an error. Remove `roles` from a tool everyone should see.
- `require("events")` gives Node's module. For the npm package, write `require("events/")`.
- `FormData` is the web standard's class: `get()` gives a `File` for a file, and `keys()` lists a name once for each of its values.
- `$bulkmail.send` ignores the `app` option. It's part of the transaction it's called in.
- `JSON.stringify` of bytes gives an array of numbers. It used to give base64 text.
- `localeCompare` sorts in dictionary order. It used to compare character codes.
- `pockethost pull` stops when it would overwrite files you edited. In scripts, pass `--force` to overwrite them.

### Added

- The mothership's Superdash has a **Fleet** item with three tabs: Map, Platform and Stats. The Live page in PocketBase's dashboard is still there.
- Edges report their request counts to the mothership for the map, and a sample of their requests while someone has it open. Upgrade the mothership first: an edge that can't report logs one warning and works as before.

### Changed

- The public activity feed is turned on and off with the `fleet-activity` settings, through the settings API or the `settings_save` MCP tool, not in the key-value store, which no longer has an HTTP API. A feed that's on stays on.

### Fixed

- On edges running Docker, apps on PocketBase 0.23 and newer see each visitor's IP address in their logs, rate limits and `e.realIP()`. They used to see the address of PocketHost's proxy for everyone. An app whose owner set the trusted proxy headers or superuser IPs is left as it is.
- The mothership sees each visitor's IP address, so its sign-in limits, logs and DPA acceptances use the visitor's own address.
- On edges running Pocker, an app that fails to start, stops or restarts no longer stays in memory with its files open.
- After an edge loses its connection to the mothership, a power-off, a suspension or a changed setting reaches the apps it's running as soon as it reconnects. It used to wait for the next request to the app, and the dashboard could stay at "Stopping..." until then.
- **edge:** when an edge starts, it deletes uploads that failed or unfinished deploys left before it stopped, and shrinks deploy caches made by older versions. They used to stay until the instance's next deploy.

### PocketOne

- Built on PocketOne v0.0.1-alpha.18.
- Every app has Superdash, a second dashboard. PocketBase's dashboard stays the default at `/_/`; **Try the new Superdash!** at its top switches, and each superuser's choice is saved. The extensions' settings pages, Mail and Billing are in both. Only superusers can sign in until an app lets its own users in.
- Superusers can read an app's code and logs and download them on the **Files** page, in both dashboards.
- Apps can give their users roles, such as Editor, made of scopes that the app's code checks with `$scopes.can` or `@request.auth.scopes`.
- Two memory fixes: a stopped app, or one that failed to start, is freed, and so is its JavaScript engine.
- Hook files (`*.pb.js`) run in strict mode, as handlers do on PocketBase: assigning a variable that was never declared throws `ReferenceError`. Declare it with `let` or `const`. An operator can turn strict mode off for one instance with `{"quickjs": {"strict": false}}` in its `extensions`.
- `$wasm` is gone. Load a `.pb.wasm` file with `require()` and call its `run()` or `runJSON()`.
- Hooks get the standard `WebAssembly`, `fetch`, `Worker` and other web APIs, and Node's built-in modules.
- A deploy that would leave less than 512 MB free on the server's disk (5% of the disk, if that's less) is refused, with an error that says how much space it needs. The app stays as it was.
- The deploy cache no longer keeps a second copy of the deployed files, and a failed deploy's uploads are deleted 30 minutes after the last one.
- `enabled: false` in an extension's section always means it isn't loaded, its commands included. `vacuum: {enabled: false}` used to mean no schedule, and now removes **Compact now** too.
- Requests to an app are faster: Robots.txt no longer reads its settings from the database each time.
- `$kv` and `$bulkmail` calls inside `$app.runInTransaction` are part of the transaction, and `$app.save()` there throws. Both used to wait forever.

## v5.0.0-alpha.14 (2026-12-24)

### Upgrading

- An app with a `pitr` section in its `pocketone.yaml` must rename it to `litestream`: point-in-time restore is now called Litestream, and `pockethost serve` and `dev` don't start with the old name. The command is `pockethost litestream` instead of `pockethost pitr`, and the flag `--litestream` instead of `--pitr`. Remove a `backups` section, and a `restore/v1` line under `providers`.

### Added

- **Public activity feed** on the mothership, off until a superuser turns it on (`fleet-activity/public` in the key-value store): `GET /api/fleet/activity/stream` and `GET /api/fleet/activity` show how busy each edge is against its own usual, which are offline, spurts, and roughly how much flows between edges, with no counts, hostnames, visitors or status codes. Successful live samples from edges are no longer written to the mothership's request log.
- Edges report the public IPv4 and IPv6 addresses their instances' outgoing calls come from (`edges.outgoing_ipv4`, `outgoing_ipv6`), and signed-in customers can read them in `edge_regions`. The region move shows the new addresses, and a copy made in another region lists the services the app connects to (`outgoing-calls`), so an owner can update a service that only accepts known addresses.
- **MCP server on the mothership** at `https://mcp.pockethost.io/mcp`: add it to any MCP client, sign in with your PocketHost account, and list, create, rename, power, domain, secrets, webhooks, options, duplicate and delete your instances, and see your account, SSH keys, API tokens and trusted IPs. Deleting an instance needs its subdomain as confirmation. The sign-in screen can limit a connection to the new `account` scope, `instances:read` or `instances`, and only the tools that connection can use are listed.
- **MCP docs page** at [/docs/mcp](https://pockethost.io/docs/mcp): connecting an MCP client, access levels, what an agent can do, and disconnecting.
- Bulk mail campaigns can be **Transactional (account notice)**: no unsubscribe footer or List-Unsubscribe headers, and unsubscribed addresses still get them (bounced and complained addresses are still skipped). For billing and account notices such as the PayPal switch email.
- Lemon Squeezy PayPal subscribers can move their billing to Stripe: the dashboard says "PocketHost is no longer accepting PayPal payments" with the cards and wallets we accept and an "Update billing method" button (and `/account/move-billing`) to anyone paying Lemon Squeezy by PayPal, which opens Billing's Stripe checkout for the same plan and quantity, charging nothing until the day Lemon Squeezy would have renewed it (a billing date, not a trial, so Stripe's page says "Subscribe", not "Try") (`GET`/`POST /api/billing/ls-move`). When the Stripe subscription starts, the mothership cancels the Lemon Squeezy one, and the old subscription stops counting from then, so instances never double and the loyalty bonus carries on.
- **Hacker LTD:** until March 1, 2027 (Pacific), past Feb 6 when the free Hacker plan retires, an account with no active paid plan can buy one lifetime instance for $99 as its own hidden SKU `hosting.slot.lifetime.hacker` (6 instances with the 5 loyalty bonus, 10 GB). Any account without a paid plan qualifies; accounts that paid before get welcome-back wording. Once per account. The dashboard shows it only to accounts the mothership says qualify (`GET`/`POST /api/billing/hacker-ltd`), and only while the SKU is active in Billing. Billing refuses the SKU to anyone else and refuses every discount.
- `login`, `link` and `--token` work with an instance superuser's own login on every edge: email and password, or a superuser's token such as an impersonate token (for a superuser with multi-factor authentication). Before, edges running Pocker took only API tokens and browser sign-in, so an instance with `api-tokens` or `oauth-server` off had no superuser sign-in. The instance's superuser IPs setting applies.

### Changed

- SES bounces and complaints reach bulk mail through the **Amazon SES** extension (`ext/ses`): SNS posts to `/api/_c/mail.feedback.ses/v1/sns` instead of `/api/_c/mail.feedback/v1/ses`, and the allowed topics and API URL are set in Settings → Mail → Amazon SES. Each bounce or complaint is credited to the campaign that sent it.

### Removed

- **Choosing or changing an instance's PocketBase version.** Each region's edges run the PocketBase their PocketOne build pins. The update API refuses `version`; create, duplicate and signup no longer take one; `GET /api/versions`, the MCP tools `pockethost_list_versions` and `pockethost_set_version`, and the mothership's hourly versions refresh are gone. The `version` field and `pockethost mothership versions list|update` stay for sfo-2's Docker instances until Feb 6, 2027.

### Fixed

- Duplicate (and so a region move) copies the operator's notes on the instance too. A test now lists every instances
  field as copied or not, with the reason, so a new field can't be left off a copy unnoticed.
- Moving a legacy unlimited PayPal subscription checked out its 250-instance allowance as the quantity (250 x $25 a month); the move now checks out Lemon Squeezy's own quantity (1), and a Billing item counts its quantity times its SKU's `grants.instances`, so the moved subscription keeps its 250 instances.

### PocketOne

- Built on PocketOne [v0.0.1-alpha.17](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.17) (PocketBase v0.43.3), up from v0.0.1-alpha.15, so this includes [v0.0.1-alpha.16](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.16) too.
- `pockethost login`, `link` and `clone` sign in a superuser with multi-factor authentication on: after the email and password, they ask for the one-time code PocketBase emails. When the app can't email one, the message says how to use a token instead.
- `pockethost clone` no longer shows a superuser's password on screen as you type it.
- `pockethost check [folder]` lists what to change in an app before it moves to the newest PocketBase, each with a fix.
- Faster JavaScript hooks and WASM modules, and hooks that no longer hold each other up while one waits.
- Bulk mail has mail templates, transactional campaigns, repeating campaigns with a run per send, and Pause and Cancel that stick while a message is being sent. Billing sells SKUs (`_billing_skus` replaces `_billing_products`; the migrations run on first start).

## v5.0.0-alpha.13 (2026-12-03)

### Upgrading

- `pockethost version` is gone: use `pockethost --version` (or `-v`). Scripts that call `pockethost version` must switch.

### Added

- The mothership sells through Billing and its Stripe processor (PocketOne's `ext/billing` and `ext/stripe`), with a Billing page in the admin and Billing's own `_billing_*` collections. Every new purchase, signed in or pay-first, goes through Billing; Lemon Squeezy takes no new sales, and its existing subscriptions keep renewing there.
- A pay-first Billing purchase gets PocketHost's account and claim: the mothership makes the buyer's account in Billing's `OnOwnerNeeded` (unverified, with the browser's open claim) and sends `account_claim`, or `account_purchase_added` when the email already has an account.
- Billing purchases earn the loyalty bonus and send the loyalty welcome, and their sales, cancels and refunds post the `lemon_*_discord` notices.

### Changed

- A user's instance count now includes their items in Billing's `_billing_items` as well as `billing_items`: the mothership's Lemon Squeezy and Stripe code counts both when it recounts a user, and a Billing write recounts its owner (a Billing item's product key is the SKU). The over-limit policy treats a Billing item as having paid before.
- The mothership's own Stripe code is gone: `/api/billing/checkout`, `/api/billing/cancel` and `/api/stripe/webhook` no longer exist, and `/api/ls/cancel` cancels only Lemon Squeezy subscriptions (the dashboard cancels Billing's through Billing).
- Stripe and Billing purchases count toward the loyalty bonus (only Lemon Squeezy ones did), and claiming a pay-first purchase into an existing account moves its Billing items too.
- The mothership no longer serves `POST /api/sns`: SES bounce and complaint notifications go to bulk mail's `/api/_c/mail.feedback/v1/ses`, which suppresses the address and, with its unverify setting on, unverifies the account.

### Fixed

- `pockethost --version` and `-v` print the version without reading `pocketone.yaml` or its `.env`, so they work on an edge from any shell. They used to fail with "not set in the .env or the environment" unless the edge's env file was passed.

### PocketOne

- Built on PocketOne [v0.0.1-alpha.15](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.15) (PocketBase v0.43.0): Billing and its Stripe, Paddle and Creem processors, of which the mothership adds Billing and Stripe (Billing asks the app for a pay-first buyer's account through `OnOwnerNeeded`); bulk mail's **Links URL** setting and recipients rechecked at send time, which the mothership's bulk mail now runs on; `--version` and `-v` answer before the config is read; the mothership's watch server stops its resolves before the database closes, so stopping it no longer panics.

## v5.0.0-alpha.12 (2026-11-27)

### Fixed

- **edge:** the dashboard shows each instance's real state again (starting, running, sleeping, failed) on every edge, docker included: an instance is running once its own `/api/health` answers, sleeping as soon as it stops, and a mothership restart no longer leaves every instance shown as sleeping (edges send what they run every minute). At startup an edge sets instances it isn't running back to sleeping.

### PocketOne

- Built on PocketOne [v0.0.1-alpha.14](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.14) (PocketBase v0.42.3): multisite hosts supervise instance status (instance.status/v1), with exit signals from pocker and docker; WASM keeps its compiled-module cache in each instance's pb_cache, so it works on edges where `$HOME` isn't set (calls no longer compile their module every time); two Pages fixes.

## v5.0.0-alpha.11 (2026-11-24)

### Upgrading

1. `pockethost` no longer reads per-remote tokens (`P1_TOKEN_<REMOTE>`, such as `P1_TOKEN_STAGING`). CI uses one token in `POCKETHOST_TOKEN` (or `P1_TOKEN`), scoped to the instances it deploys to. To use another token for one command, set the variable for that command only.

### Added

- `pockethost` reads its CI token from `POCKETHOST_TOKEN`, the variable the npm CLI used, so existing CI secrets keep working. `P1_TOKEN` is the fallback when `POCKETHOST_TOKEN` isn't set. The deploy API's missing-token message names `pockethost login` and `POCKETHOST_TOKEN`.

### Changed

- **mothership:** signed-in users can read which region each edge is in (region slug, name and country) from the new `edge_regions` view, which the dashboard uses for instance region flags. The `regions` collection is now superuser-only, like `edges`.

### PocketOne

- Built on PocketOne [v0.0.1-alpha.13](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.13) (PocketBase v0.42.3): `P1_TOKEN` is the only token variable PocketOne reads; an instance's firewall settings (rate limits, trusted IPs) apply on edges fed by the mothership again; pocker's Env hook puts host values in every instance's environment over its secrets; realtime messages reach each client in the order they were sent; jsvm timers (`setTimeout`, `setInterval`, `queueMicrotask`), cancellable `.async` calls (`AbortSignal`) and async handlers that await up to 15 minutes; Pages `.ts` routes and `ctx.realtime.subscribe`; ext/llm replaces ext/agent, plus the key-value store (ext/kv) and LLM Search (ext/llm-search).

## v5.0.0-alpha.10 (2026-11-21)

### PocketOne

- Built on PocketOne [v0.0.1-alpha.12](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.12) (PocketBase v0.42.3), the release with the jsvm map race fix that alpha.9 took from PocketOne main. No change in behavior from alpha.9: `pockethost version` now names the PocketOne release.

## v5.0.0-alpha.9 (2026-11-22)

### Fixed

- **mothership:** no longer crashes with `fatal error: concurrent map iteration and map write` when a JS hook gets a record or other value that another goroutine is writing (PocketOne's jsvm measured values by walking maps it didn't own; seen on the mothership 2026-11-21 23:23 UTC).

### PocketOne

- Built on PocketOne main [8ecf9639b](https://github.com/pocketonehq/pocketone/commit/8ecf9639b) (after v0.0.1-alpha.11, PocketBase v0.42.3): jsvm no longer walks maps other goroutines own, and an audit of the live Go maps JS can reach; PocketOne branding and a pocketone.dev docs link in the dashboard; ext/agent's built-in model on nollama's engine.

## v5.0.0-alpha.8 (2026-11-21)

### Upgrading

- Edges follow the mothership lazily (PocketOne's instance.watch/v1): deploy the mothership first (it serves the stream beside `GET /api/mirror`), with `PH_APEX_DOMAIN`, `PH_HTTP_PROTOCOL`, `APP_URL` and `PH_DOC_URL` in its environment when they differ from the defaults (pockethost.io, https:, app.<apex>, <apex>/docs). Then the edges, one at a time. `pockethost edge check` is gone.

- The npm `pockethost` CLI no longer works with PocketHost (it signed in through the mothership's old `/api/pat/*` routes, which are gone). Use the `pockethost` or `pocketone` binary.

### Added

- `pockethost` is the whole PocketOne binary: `serve`, `link`, `login`, `deploy`, `dev`, `clone`, `pull`, `logs`, `pages`, `superuser`, `upgrade` and every other `pocketone` command work the same under `pockethost`, so it's the one thing PocketHost users install. The server commands (`edge`, `docker`, `mothership`, `version`) are unchanged. `pockethost upgrade` gets PocketHost's own releases.
- Windows builds (amd64 and arm64) on every release, beside Linux and macOS. Install with [Scoop](https://scoop.sh): `scoop bucket add pockethost https://github.com/pockethost/scoop-bucket`, then `scoop install pockethost`. On macOS and Linux without Homebrew: `curl -fsSL https://pockethost.io/install.sh | sh`.
- The same release targets as PocketOne: Linux on amd64, arm64, armv7, s390x and ppc64le, and `.deb`, `.rpm` and `.apk` packages for each that install `pockethost` with a systemd service (`pockethost serve` as the pockethost user, data in `/var/lib/pockethost`, config in `/etc/pockethost`).
- Docker edges take an instance's own superusers on the deploy API and `remote/v1`: `pocketone link https://<instance>.pockethost.io` signs in with one of the instance's superusers (email and password; the owner's PocketHost login when it's synced in), and that login deploys, pulls, reads logs and restarts. The edge asks the instance whether it accepts the token (cached 30 s). Pocker edges already took the instance's own tokens.
- On pocker edges the deploy API and `remote/v1` also take an instance's own API tokens (its superusers'), so `pocketone login <instance URL>` and `pocketone clone <instance URL>`, which sign in to the instance in the browser, work on PocketHost as on any PocketOne app. Scopes as on a single app: none or `deploy` deploy, `deploy:read` reads. Docker edges take only PocketHost tokens and logins.

### Changed

- **edge:** deploy/v1 and remote/v1 take a token with or without `Bearer ` (as PocketBase does), so `pocketone remote status` and `remote restart`, which send it bare, work on PocketHost; the missing-token message says `pocketone login`.
- Edges no longer hold every instance: each opens one stream to the mothership, asks for a hostname the first time a request names it, and gets its changes after that (no dump, realtime subscription or drift poll). The mothership maps instances for each edge (host claims, blocks, superusers, firewall, forwarding). An edge keeps serving what it has while the mothership is unreachable, and starts over when the stream comes back. Duplicates reach their edge as its standing set; webhooks and the nightly vacuum list this edge's instances with one small query.
- Backup tokens are derived on each edge from its own `backup_token_secret`; the mothership never holds the secret.

- Deploys are no longer recorded: edges stop writing to the mothership after each deploy, and a mothership migration deletes the `deploys` collection and its rows. Deploy commits ignore the `commit`, `message` and `source` older clients send, and no longer answer with a `deployId`.
- API tokens are PocketOne API tokens (`pbt_…`, ext/api-tokens) on the mothership, with `instances` / `instances:read` scopes limited to some instances by value (`instances=<id>`). Existing `ph_pat_…` tokens keep working: each one moves over on its first use, with the same access and expiry.
- Edges check tokens with the mothership's api-tokens.verify/v1 instead of `/api/pat/verify`.
- The dashboard's API Tokens page creates and revokes tokens through the token API; a token's instances can't be edited any more (create a new token instead).
- Edges no longer read users: the mothership works out what each instance gets from its owner (blocked when the owner is suspended, has no paid instances or isn't verified; the owner's login for admin sync; the owner's trusted IPs; who may deploy) and writes it on the instance. Edges load and watch instances and edges only, and stop fetching owner logins one by one at start. Deploys now also refuse an instance whose owner has no paid instances or isn't verified, not only a suspended owner.
- **edge:** deploys run on PocketOne's deploy extension (ext/deploy) at `/api/_c/deploy/v1` only, reading and writing instance files through the runtime's instance.fs/v1; PocketHost's own copy of the deploy API is gone. The old `/_ph/deploy/v1` path (the npm CLI's) is gone, and each instance's upload cache moves from `DATA_ROOT/deploys/<id>` into the instance's folder. Deploys still send only what changed (files already in the folder count as uploaded), and the old `DATA_ROOT/deploys` folders can be deleted. The dashboard's live log view (`POST /logs`) is unchanged.
- The mothership's edge dump (`GET /api/mirror`) no longer carries users, and `/api/userToken` is gone: no edge reads either.
- **edge:** Duplicate no longer copies the original's `pb_cache` (extensions' disposable files, including deploy's upload store) or `.pb_deploy`; the copy builds its own.
- Instance ownership has its own table on the mothership, `instance_owners` (instance, user, sync_login), copied from `instances.uid` and `instances.syncAdmin`, which are removed. The dashboard's instance access, the `stats` view, the instance handlers, token scopes, disk-usage sums and the over-limit policy go through it; the Node jobs still on sfo-2 (SFTP, over-limit, archiving) read it too. Deleting a user still deletes their instances.
- **mothership:** a standard PocketOne app: it reads `pocketone.yaml`'s `app` section like any PocketOne app (`dir`, `dev`, `encryption_env`, `query_timeout`, `js_limits`; flags still win) and registers PocketOne's standard extensions (settings, templates, cache, API tokens, remotes, mcp, pages, storage, s3redirect, pitr, backups, deploy, wasm, uicache, agent, agent-chat), each switched off with `<name>: {enabled: false}` in `pocketone.yaml`. Bulk mail stays the mothership's own (PocketOne's bulkmail extension is kept off: both would send from the same queue). Point-in-time restore (pitr) is on by default and keeps its history in `pb_data/litestream/`. `--hooksPool` is gone.

### Fixed

- Custom domains are lowercase: the mothership's instance update API lowercases them, any other write of a mixed-case custom domain is refused, the in-use check ignores case, and the dashboard lowercases what you type. Edges now find an instance whose custom domain was stored with capitals (it no longer 404s on the first request to an edge).

### PocketOne

- Built on [PocketOne v0.0.1-alpha.11](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.11) (PocketBase v0.42.3): install.sh and Linux packages, Scoop and the pocketonehq tap, `pocketone clone`, deploys that stop on changes made on the remote, the deploy API's bundles, superuser sign-in in the browser, contract streams that no longer drop every 5 minutes, edge forwarding that no longer holds a restarted far owner's requests, instance.tokens/v1, API token scope values, api-tokens.verify/v1, one runtime per host, instance.fs/v1, no deploy history, the lazy mirror, pb_cache hoisted out of instance folders, standard-member switches.

## v5.0.0-alpha.7 (2026-11-19)

### Fixed

- **edge:** Pocker instances start on alpha.6's PocketOne: the API Tokens rename migration (and any collection rename on a Pocker instance) failed with `near "RENAME": syntax error` because the sandboxed database fell back to generic SQL. Edges have run this fix since 2026-11-19 as `5.0.0-alpha.6+sqlfix`.
- **mothership:** PocketHost API tokens work again with the CLI (login, list, create): PocketBase v0.42 refused them as unknown tokens.
- `pockethost --version` names the PocketBase version PocketOne is built on (it said 0.42.2 on alpha.6).

### PocketOne

- Built on [PocketOne v0.0.1-alpha.9](https://github.com/pocketonehq/pocketone/releases/tag/v0.0.1-alpha.9) (PocketBase v0.42.3).

## v5.0.0-alpha.6 (2026-11-19)

### Added

- **edge:** every Pocker instance gets PocketOne's new standard extensions: WASM (modules in `pb_hooks`), UI Cache (dashboard cache headers that let updates through), S3 Fallback (off until its `storage` section), and Agent and Agent Chat (off until the instance names a model or an API).

### Changed

- **edge:** the Tokens extension is now API Tokens on every Pocker instance: its collections are renamed on the instance's first start, JS hooks use `$apiTokens` (was `$tokens`), and its API moved to `/api/_c/api-tokens/v1`.

### Fixed

- **mothership:** `GET /api/mirror` (the edges' full dump) is served in Go instead of the JS hooks: about 10 times faster, edges asking at once are served in parallel and share one dump, so a mothership restart no longer queues every edge behind the others. The JSON is unchanged.

- **mothership:** its JS runs with budgets for whole-table jobs again (1 GiB of memory, 5 min of JS time and 30 min of wall time per task, and requests wait up to 5 min for the JS VM instead of 30 s, so every edge's resync gets its dump after a restart), so the edges' `/api/mirror` dump no longer runs out of QuickJS's 64 MiB tenant default and answers 400. `app.js_limits` in a `pocketone.yaml` beside the binary (or `--config`) overrides each one; `--hooksPool` is ignored.

### PocketOne

- Built on [PocketOne v0.0.1-alpha.8](https://github.com/pockethost/pocketone/releases/tag/v0.0.1-alpha.8) (PocketBase v0.42.3).

## v5.0.0-alpha.5 (2026-11-17)

### Added

- **edge:** every Pocker instance automigrates: creating, changing or deleting a collection over the API or the dashboard writes its JS migration into the instance's `pb_migrations`, as on a docker instance.
- **edge:** every Pocker instance gets PocketOne's new standard extensions: Cache, Templates (edit the OAuth sign-in pages) and Vacuum (scheduled database compaction, set in Settings → Backups).

### Changed

- **edge:** a `pb_hooks` or settings change restarts a Pocker instance: the running app stops once its requests finish (up to 10s), then a fresh one starts; requests that arrive meanwhile get 503 with `Retry-After`. In production a broken hook file leaves the instance down (502 naming the file) until it's fixed.

### Fixed

- **edge:** a long-running Pocker instance serving PocketPages no longer runs out of JS memory after a few thousand page renders.
- **edge:** on the docker runtime, each instance's output (startup errors included) is written to its `logs/exec.log` again, so the dashboard's instance log shows it; it had stayed empty since the switch from the Node edge.

### PocketOne

- Built on [PocketOne v0.0.1-alpha.7](https://github.com/pockethost/pocketone/releases/tag/v0.0.1-alpha.7) (PocketBase v0.42.2).

## v5.0.0-alpha.4 (2026-11-16)

### Upgrading

1. `pockethost` reads `P1_TOKEN`, `P1_TOKEN_<REMOTE>` and `P1_CONFIG_DIR` now, no longer `POCKETHOST_TOKEN`: rename them in CI and scripts that run this binary. The npm `pockethost` CLI is unchanged.
2. `pockethost login` and `link` no longer take a password (`--email`, `--password`): sign in through the browser (`--device` on a machine without one), or pass an API token with `--token`, `--token-stdin` or `P1_TOKEN`. A browser login made before this release can't renew once the remote is upgraded: log in again when it expires.

### Changed

- **edge:** every Pocker instance's JS (hooks, routes, migrations) runs on QuickJS instead of goja. Hook files now share one global scope, handlers can be `async`, and each instance's JS has a hard 64 MiB memory cap.
- **mothership:** its embedded JS app runs on the same QuickJS engine.
- A request with an unknown or expired `Authorization` token now gets a 401 instead of going on as a guest (PocketBase v0.42).

### PocketOne

- Built on [PocketOne v0.0.1-alpha.6](https://github.com/pockethost/pocketone/releases/tag/v0.0.1-alpha.6) (PocketBase v0.42.2).

## v5.0.0-alpha.3 (2026-11-16)

### Added

- **edge:** every Pocker instance gets PocketOne's standard extensions: API tokens with OAuth sign-in, MCP at `/mcp` (agents connect with `https://<instance host>/mcp`), PocketPages, PITR, settings, bulk mail and the rest. Before, instances got only PITR, settings and PocketPages. An instance can turn one off with `extensions.<name>.enabled: false`.

### PocketOne

- Built on [PocketOne v0.0.1-alpha.4](https://github.com/pockethost/pocketone/releases/tag/v0.0.1-alpha.4): Pocker requires the standard set, so no instance starts without it.

## v5.0.0-alpha.2 (2026-11-16)

### Upgrading

1. In each edge's `pocketone.yaml`, replace the `provider: pocker` or `provider: docker` line with `multisite: {}`. The edge's `pocker:` or `docker:` section picks the runtime; the old key now stops the edge from starting.

### Added

- **pocketone command:** `pocketone deploy`, `dev`, `pull` and `pocketone remote whoami | status | restart | logs` work against PocketHost instances, with a PocketHost token (`pocketone login <instance URL>`, then paste the token). The edge answers PocketOne's `deploy/v1` and `remote/v1` for every instance it runs; the npm `pockethost` CLI keeps working as before.

### PocketOne

- Built on [PocketOne v0.0.1-alpha.3](https://github.com/pockethost/pocketone/releases/tag/v0.0.1-alpha.3) (PocketBase 0.41.1), with extension contracts: instances also get the `settings` extension, so PITR's own-bucket setting on Settings → Backups keeps working.

## v5.0.0-alpha.1 (2026-11-15)

The first versioned release of the `pockethost` binary. Its numbers continue past the npm `pockethost` CLI (4.x), which it will replace.

### Added

- **`pockethost version`** (also `--version`): this release, and the PocketOne and PocketBase versions it's built on.
- Prebuilt binaries for Linux and macOS, and a Homebrew formula: `brew install pockethost/tap/pockethost`.

### PocketOne

- Built on PocketOne `main` at `4700768d` (after v0.0.1-alpha.1), on PocketBase v0.41.1.
