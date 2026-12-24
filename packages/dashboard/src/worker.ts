// The pockethost.io Worker script. Everything is static assets except /api/*, which is proxied to the mothership
// (wrangler.jsonc's assets.run_worker_first sends it here first).
//
// The mothership's Application URL is https://pockethost.io, so links and webhook addresses it builds start there. A
// proxy, not a redirect, so a POST (a one-click unsubscribe, a signed webhook) arrives as a POST with its body unchanged.

import { proxied } from './worker-proxy'

type Env = { ASSETS: { fetch: (req: Request) => Promise<Response> } }

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const p = proxied(req)
    return p ? fetch(p) : env.ASSETS.fetch(req)
  },
}
