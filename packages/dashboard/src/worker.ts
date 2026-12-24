// The pockethost.io Worker script. Everything is static assets except the paths in wrangler.jsonc's
// assets.run_worker_first, which reach this script first.
//
// /api/_c/mail.suppression/* is proxied to the mothership. Bulk mail sent on 2026-12-20 carried unsubscribe and
// email settings links (and List-Unsubscribe headers) on https://pockethost.io, which serves no API. A proxy, not a
// redirect, so the one-click unsubscribe POST (RFC 8058) arrives as a POST with its body.
//
// Billing's webhook and payment page and the SES endpoint are proxied too, so the addresses the mothership builds from
// its Application URL work. Their bodies are signed and pass through unchanged.

import { proxied } from './worker-proxy'

type Env = { ASSETS: { fetch: (req: Request) => Promise<Response> } }

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const p = proxied(req)
    return p ? fetch(p) : env.ASSETS.fetch(req)
  },
}
