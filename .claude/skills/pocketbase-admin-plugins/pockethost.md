# Admin Plugins on PocketHost

## Where plugins run

| App | PB version | Admin plugins | Notes |
|-----|------------|---------------|-------|
| **Mothership** | The one PocketOne pins | Yes | Operator tooling, internal dashboards |
| **Customer instances** | Pocker edges: the one PocketOne pins; docker edges: the instance's `version` | Only if **≥0.37** | Deployed with `pockethost deploy` |

## Mothership layout

```
packages/server/src/mothership-app/
  pb_hooks/                    ← tsdown output (generated)
    mothership.pb.js
  pb_admin_ext/                ← static extension trees (hand-maintained)
    live/
      main.js
  src/lib/handlers/
    adminPlugins/hooks.ts      ← $app.onServe uiExtensions registration
```

Registration hook is bundled by tsdown. Static assets under `pb_admin_ext/` are copied/deployed as plain files.

### Dev workflow

1. `pnpm dev:mothership-hooks` — watch tsdown when editing registration hook.
2. Edit `pb_admin_ext/*/main.js` — refresh admin UI to pick up `/_/extensions.js` (main.js changes often hot-refresh).
3. Superuser auth: `_superusers` collection.

### Deploy

The production mothership is the Go binary. It embeds `pb_hooks/`, `pb_migrations/` and `pb_admin_ext/live` from `packages/pockethost-go/mothershipapp/app/`, a copy made by `pnpm sync:mothership-embed` (`pnpm check:mothership-embed` fails when it is stale). Run the sync after changing `pb_admin_ext/` or the hooks, and commit both trees. Build rules: [`packages/server/src/mothership-app/AGENTS.md`](../../../packages/server/src/mothership-app/AGENTS.md).

## Customer instances

- `pockethost deploy` uploads instance `pb_hooks/` and sibling dirs.
- The instance restarts when `pb_hooks` change, so hooks load from a consistent tree.
- Document minimum PB **0.37** if your product relies on admin plugins.
- On docker edges, instances run the release their `version` picks; don't assume a recent PocketBase there.

## Firewall / routing

Admin UI is served by PocketBase on the instance/mothership origin. No PocketHost firewall changes needed for `/_/extensions/*` — same host as `/_/` admin routes.

## Testing checklist

- [ ] `GET /_/extensions.js` returns JS after superuser login context (or anonymously if route is public — verify behavior on your version)
- [ ] Header link appears when superuser is authenticated
- [ ] `app.pb.collection(...)` calls succeed with superuser rules
- [ ] Extension works on target PB version (0.37 vs newer — spot-check `app` shape in console)
