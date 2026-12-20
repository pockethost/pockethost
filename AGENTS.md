# PocketHost

PocketHost is a multi-tenant PocketBase hosting platform. This monorepo holds the platform code and the website.
Instructions here are for coding agents and contributors; read them before changing code.

## Layout

| Path | What it is |
|---|---|
| `packages/pockethost-go` | The `pockethost` Go binary, built on [PocketOne](https://github.com/pocketonehq/pocketone) and its extensions. It is a full PocketOne binary (`serve`, `link`, `dev`, `deploy`, `logs`, ...) and the customer CLI, plus operator commands: `pockethost edge serve --config pocketone.yaml` (every edge; Pocker runs instances in-process, docker runs one container per instance) and `pockethost mothership` (control plane). See its README. |
| `packages/server` | The legacy Node stack. No edge runs it. A few of its commands still run as pm2 jobs (`ecosystem.config.cjs`: the SFTP server, over-limit, backup archiving, orphan purge and others), and its mothership app is the source of the mothership's JS hooks. |
| `packages/server/src/mothership-app` | The mothership's PocketBase app: TS handlers bundled by tsdown into `pb_hooks/`, plus migrations. Runs in PocketBase's Goja JSVM, not Node. |
| `packages/dashboard` | SvelteKit site: marketing, docs (`src/routes/(static)/docs/`), blog, customer dashboard. |
| `packages/cli` | The retired npm `pockethost` package (formerly `phio`): every command prints how to install the Go `pockethost` binary and exits. |
| `packages/pockethost-instance` | Docker image the legacy Node edge used for per-instance containers. The Go docker runtime uses its own base image (`docker.image` in `pocketone.yaml`). |

Stack: TypeScript (ESM), pnpm workspaces, Commander, PocketBase JS SDK; Go 1.27 for `packages/pockethost-go`.

## Build and test

- `pnpm install`, then `pnpm check:push` before any push or before calling work ready to merge. `.husky/pre-push` runs
  it, so `git push` fails if any step fails: Prettier (`pnpm lint`), `tsc` for server and CLI, the CLI bundle plus
  `node packages/cli/dist/cli.js --version`, `svelte-check` for the dashboard, the mothership hook freshness check
  (`pnpm check:mothership-hooks`, builds into a temp folder and never writes `pb_hooks/`), the embedded-copy check
  (`pnpm check:mothership-embed`), and `vitest`. Skip it mid-exploration or when told to skip hooks; never
  `--no-verify` otherwise. Procedure and failure fixes: the `check-push` skill.
- `pnpm check:ci` (`check:push` plus the dashboard build) before merging changes under
  `packages/dashboard/src/routes/(static)/`, URL- or query-driven UI, `prerender`/`ssr`/`csr` settings, or
  Svelte/Vite config. `check:push` alone does not catch prerender failures.
- Mothership hooks: edit TS under `packages/server/src/mothership-app/src/`, never `pb_hooks/` by hand. Rebuild with
  `pnpm --filter pockethost-mothership-app build`, then `pnpm sync:mothership-embed` (the Go binary embeds a copy) and
  commit both outputs. Import and JSVM rules: `packages/server/src/mothership-app/AGENTS.md`.
- Go: from `packages/pockethost-go`, `GOTOOLCHAIN=local go build -o /dev/null ./... && go vet ./... && go test ./...`.
  A plain `go build` writes a binary into the tree; never commit binaries. Stage files by name, not `git add -A`.
- Some dashboard tests need `pnpm --filter @pockethost/dashboard exec svelte-kit sync` in a fresh checkout.
- If a change alters anything a customer sees or does (dashboard, CLI, instance behavior, limits, billing, policy),
  update the end-user docs under `packages/dashboard/src/routes/(static)/docs/` in the same change.
- Before a push, decide whether its user-facing changes need a docs update and a blog post.

## Conventions

- Prefer factory functions returning an API object (`createX`, `mkX`) over classes; early returns; match the file's
  existing conventions (`@` imports in `packages/server`).
- Customer-facing copy (UI strings, docs, blog): no em dashes and no semicolon-joined clauses. Audience and wording:
  "Customer docs and copy" below.
- Every edge runs `pockethost edge serve`. There is no compatibility promise for older Go edge configs or commands.

## Guardrails

- Don't start hosting services (`mothership`, `firewall`, `edge`, `serve`) or run production builds and deploys unless
  the task needs it. They spawn instances and bind ports.
- Before the first `serve` of any fresh PocketBase data dir, create a superuser from the CLI
  (`pocketbase superuser upsert admin@example.com password --dir=<dir>`).
- This repo is public. Plans, roadmaps, backlog, internal notes and customer data don't belong here, including at the
  root. Maintainers keep them in a private sibling repo.

## Customer docs and copy

Blog posts, `/docs`, dashboard copy and marketing are for people who host PocketBase on PocketHost.

- Explain what they see and do in the dashboard, the CLI, the PocketBase admin and their app, and what PocketHost does
  for them (deletes, vacuums, restarts, billing) in plain language.
- Data portability is one sentence: they can export their files and run PocketBase on their own hardware. Don't write
  that runbook.
- No self-host runbooks for PocketHost (`serve`, `edge purge-orphans`, `edge vacuum`, PM2, `$DATA_ROOT`, `$PH_HOME`,
  env tuning), no "if you self-host" sections, no operator recovery steps (quarantine `mv`, `sqlite3 VACUUM` on a node,
  `pnpm dev:cli`). Contributor skills may name those commands; customer docs may not.
- Call them **instances**, never "slots" or "PocketBases". Code and billing identifiers (`subscription_quantity`,
  `hosting.slot.*` SKUs) keep "slot"; don't let it leak into copy. **PocketBase** is the software; **Pay Per
  PocketBase** is the product name.
- The model is pay per instance: a customer can have as many instances as they pay for, all of them can run, and
  powered-off instances still count. Never write "unlimited instances" or describe a cap on powered-on instances.
- New accounts pay per instance; there is no free tier for new signups. Older accounts may still be on the legacy free
  Hacker plan: call it "the Hacker plan". Don't write "free tier", "Free plan", Pro or Agency tiers, or "Pro
  subscribers" (say "subscribers"). Third-party free tiers are fine to mention. Prices live on `/pricing`
  (`packages/dashboard/src/routes/(static)/pricing/`); disk storage policy on `/docs/limits`.

Bad: `Self-hosters can preview with: pockethost edge purge-orphans --dry-run`

Good: `When you delete an instance, it leaves your account immediately. PocketHost holds the files for 30 days, then
removes them. That hold is not a backup.`

## When editing billing code

(`packages/server/src/common/billing/`, `packages/server/src/mothership-app/src/lib/handlers/lemon/`,
`packages/pockethost-go/cmd/pockethost/mothership_billing*.go`, `mothership_ls_*.go`, `mothership_hacker_ltd.go`,
dashboard `pricing/` and `account/`)

- Two payment providers: Lemon Squeezy and Stripe. Each `billing_items` row records its provider; Lemon Squeezy
  subscriptions can move to Stripe (`account/move-billing`, `mothership_ls_move.go`), and the moved Lemon Squeezy item
  stops counting when the Stripe subscription starts. Instance counts sum the mothership's `billing_items` and
  PocketOne Billing's `_billing_items` (`mothership_billing.go`).
- The Hacker LTD offer is its own SKU (`hosting.slot.lifetime.hacker`); eligibility and the offer window are in
  `mothership_hacker_ltd.go`.
- `SubscriptionType.Premium` / `'premium'` = an active Pay Per PocketBase subscriber (monthly or annual); the enum name is
  historical. `users.subscription === 'free'` is a legacy DB value, not a product tier.
- `subscription_interval`: `month`, `year` or `life` (lifetime and legacy Flounder).
- `subscription_quantity` = paid instance count, always recomputed from active `billing_items` rows. The dashboard caps
  total instances at it; the edge refuses to run an account's instances when it is 0.
- Grandfathered accounts (Legacy, Flounder, Founder, early `subscription=free` rows) keep their prior entitlements; their
  webhook mappings stay in `common/billing/providerMappings.ts`.
- `common/subscriptionLimits.ts` holds old DB/file split constants for the account page meters. They predate the disk
  storage policy, and nothing meters or enforces disk storage in code.
- Feature gates: check an active hosting entitlement, not bare `subscription !== 'free'`, unless the gate only blocks
  lapsed accounts.
- Lemon Squeezy wiring: the `lemon-squeezy-integration` skill (`pockethost.md`). Stripe: the Go files above and
  PocketOne Billing.

## When editing the customer CLI or the file access it depends on

(`packages/cli/**`, `packages/dashboard/src/routes/(static)/docs/cli/**`,
`packages/server/src/services/InstanceFileAccess/**`, `packages/server/src/cli/commands/SftpCommand/**`,
`packages/server/src/cli/commands/EdgeCommand/FtpCommand/**`)

- The customer CLI is the Go `pockethost` binary (`packages/pockethost-go`). `deploy`, `dev`, `clone` and `pull` use
  PocketOne's deploy API (`deploy/v1`) on the edge, not SFTP; see the pockethost-go README's Deploy API section.
- `packages/cli` is the retired npm `pockethost` package (retired 2026-11-21): every command prints how to move to the
  Go binary and exits with an error. Keep its README and that message accurate; it gets no new features.
- SFTP (`sftp serve`, `InstanceFileAccess`, port 2222, Ed25519 deploy keys) is served by the Node stack as a pm2 job
  and retires Feb 6, 2027. Changes there affect customers who still use SFTP clients. Legacy FTPS (`edge ftp`) is
  separate.
- The hosting stack (`@pockethost/server`) needs Node 24.
- User-facing CLI changes (commands, flags, behavior) ship in the same change with docs in
  `packages/dashboard/src/routes/(static)/docs/cli/+page.md` (same command names, flags, defaults). Skip for
  internal-only work. A blog post doesn't replace it.

## Scoped instructions and skills

Folder-scoped instructions live in nested `AGENTS.md` files (each with a `CLAUDE.md` that imports it):
`packages/dashboard/`, `packages/dashboard/src/routes/(static)/blog/`, `packages/server/src/mothership-app/`.
Reusable skills live in `.claude/skills/<name>/SKILL.md`.
