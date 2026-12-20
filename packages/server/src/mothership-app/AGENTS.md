# Mothership app (`packages/server/src/mothership-app`)

The mothership's PocketBase JS app. Source: `src/lib/handlers/` and `src/hooks/`. tsdown bundles it into
`pb_hooks/mothership.js` (plus `mothership.pb.js`); `packages/pockethost-go/mothershipapp/app/` embeds a copy in the Go
binary. The hooks run in PocketBase's Goja JSVM, not Node; tsdown targets Node for bundling only.

## New behavior goes in Go

New mothership behavior goes in Go (`packages/pockethost-go`, `cmd/pockethost/mothership_*.go`), not in new JS hooks
(`routerAdd`, `onRecord*`, `cronAdd`): the mothership runs one JS VM, so JS hooks queue behind each other. Changing an
existing JS hook means porting it to Go and deleting the JS one in the same change. Exception: the billing hooks
(`src/lib/handlers/lemon/`) stay JS until the Lemon Squeezy code is removed.

## Imports

| OK | Not OK |
|---|---|
| `$common/<file>` → `packages/server/src/common/<file>` (must be JSVM-safe) | the `$common` barrel for runtime imports (pulls in unrelated Node code) |
| `$util/*` under `src/lib/util/` | CLI services, dashboard code, npm packages that use Node or browser APIs |
| relative imports within `mothership-app/` | Node `crypto`, `fs`, `async`/`await` in bundled code |
| PocketBase globals (`$app`, `$security`, …); type-only `$common` imports (erased) | |

Shared logic used by hooks and by the CLI or dashboard lives in `common/`. `tsconfig.json` maps `"$common/*"` to
`../common/*`.

## JSVM-safe common code

Code in `common/` that gets bundled into `pb_hooks` must be:

- synchronous only: no `async`/`await`, Promises or timers;
- free of Node and browser-only APIs (`atob`, `fetch`, the `crypto` module);
- free of deps that pull in BigInt-heavy crypto (for example `@noble/*`) unless verified in Goja.

Prefer manual byte and base64 parsing over platform helpers. Read the `pocketbase-jsvm` skill's `constraints.md` before
adding hook-facing helpers to `common/`.

## Custom route JSON bodies

Use `e.bindBody()` with a `DynamicModel`, then `JSON.parse(JSON.stringify(data))` before validators. Don't use
`JSON.parse(readerToString(e.request.body))` except for webhooks that verify a signature over the raw body. Wrap
`$common` validation `Error` throws as `BadRequestError`. Details: the `pocketbase-jsvm` skill's `request-body.md` and
`quirks.md`.

## `$app.store()`

Never store or mutate plain JS objects in `$app.store()` across concurrent requests: the Goja VM pool makes that a racy
panic under load. `JSON.stringify`/`JSON.parse` at the read and write boundaries, and use `setFunc` for read-modify-write.
Details: the `pocketbase-jsvm` skill's `app-store.md`.

## After every hook change

1. `pnpm --filter pockethost-mothership-app build`.
2. Zero `[UNRESOLVED_IMPORT]` warnings. `Module not found, treating it as an external dependency` means the hook fails
   silently at runtime in the JSVM: fix the tsconfig path or the import first.
3. `pnpm sync:mothership-embed`, then `pnpm check:mothership-hooks` and `pnpm check:mothership-embed` before committing
   (CI enforces fresh outputs).

`pb_hooks/mothership.js` and `mothership.pb.js` are generated. Edit TypeScript only.
