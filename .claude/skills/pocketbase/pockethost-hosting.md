# PocketHost Hosting

PocketHost provisions and runs PocketBase instances at `*.pockethost.io`.

## Instance files

Use the `pockethost` CLI (`link`, `deploy`, `dev`, `clone`, `pull`, `logs`) to work with an instance's files. It talks
to the edge's deploy API. SFTP at `ftp.pockethost.io:2222` still works for older setups and retires Feb 6, 2027.
An instance folder holds:

| Directory | Purpose |
|-----------|---------|
| `pb_data/` | SQLite DB, internal state |
| `pb_data/backups/` | Database backups |
| `pb_data/storage/` | Uploaded files |
| `pb_public/` | Public static files |
| `pb_migrations/` | JS/Go migrations |
| `pb_hooks/` | JSVM server-side hooks |

Changing `pb_hooks/` triggers an instance restart on PocketHost so hooks reload.

## Connecting from apps

```ts
import PocketBase from 'pocketbase'

const client = new PocketBase('https://my-project.pockethost.io')
```

Use the instance subdomain URL, not localhost, for production apps.

## This monorepo structure

| Path | Role |
|------|------|
| `packages/pockethost-go/` | The `pockethost` Go binary: customer CLI, edges (instance orchestration) and the mothership |
| `packages/server/` | Legacy Node stack: a few pm2 jobs (SFTP server and maintenance commands) |
| `packages/server/src/mothership-app/` | Mothership JS hooks and migrations (TS source, bundled and embedded in the Go binary) |
| `packages/server/src/instance-app/` | Platform hooks mounted into docker-runtime instances (Go embeds a copy in `packages/pockethost-go/edge/instanceapp/`) |
| `packages/dashboard/` | PocketHost web dashboard (SvelteKit) |

Mothership hook source lives in `packages/server/src/mothership-app/src/`; `pb_hooks/` there is generated.

## Runtimes and sandbox

Edges run instances with one of two runtimes. Pocker runs every instance in-process in the `pockethost` binary, each
confined by PocketOne's `ext/sandbox`: file access stays in the instance folder, `$os.cmd`, `$os.exec`, `$os.exit`
and `$filesystem.local` fail, `$os.args` is empty, and `$os.getenv` sees only the instance's own secrets. Every JS
call has a time limit. The docker runtime runs each instance in its own container on the PocketBase release its
`version` picks. Prefer `$app`, `$http` and record APIs over `$os`.

## Docs in this repo

Dashboard docs: `packages/dashboard/src/routes/(static)/docs/`
