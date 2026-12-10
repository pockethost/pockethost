import { PUBLIC_APEX_DOMAIN } from '$src/lib/appEnv'

/**
 * Each region has a proxied DNS record `ping-<region>.<apex>` pointing straight at one of its edges (not through the
 * proximity load balancer on `*.<apex>`), so a request to it is timed from the browser to that region. Every edge
 * answers its daemon health path on any host, itself. That path is outside `/api`, so pings don't count against
 * Cloudflare's per-IP API rate limit (50 per 10 s), which the customer's own dashboard and instances share.
 */
export const regionProbeUrl = (region: string) => `https://ping-${region}.${PUBLIC_APEX_DOMAIN}/_api/daemon/health`

const TIMEOUT_MS = 3000

/**
 * One round trip to `region`, in ms, or undefined when it failed or timed out. The health path sends no CORS headers,
 * so this is a no-cors request: the response is opaque, but the fetch resolves when it arrives, which is all a ping
 * needs.
 */
export const pingRegion = async (region: string): Promise<number | undefined> => {
  const ctrl = new AbortController()
  const timer = setTimeout(() => ctrl.abort(), TIMEOUT_MS)
  try {
    const start = performance.now()
    await fetch(regionProbeUrl(region), { cache: 'no-store', mode: 'no-cors', signal: ctrl.signal })
    return Math.round(performance.now() - start)
  } catch {
    return undefined
  } finally {
    clearTimeout(timer)
  }
}

/** Best of `tries` sequential pings: the first pays for DNS, TCP and TLS, the rest reuse the connection. */
export const bestPing = async (region: string, tries = 3): Promise<number | undefined> => {
  let best: number | undefined
  for (let i = 0; i < tries; i++) {
    const ms = await pingRegion(region)
    if (ms !== undefined && (best === undefined || ms < best)) best = ms
  }
  return best
}

/** The region with the lowest latency, or undefined when none answered. */
export const fastestRegion = (latency: Record<string, number | undefined>): string | undefined => {
  let best: [string, number] | undefined
  for (const [id, ms] of Object.entries(latency)) {
    if (ms !== undefined && (!best || ms < best[1])) best = [id, ms]
  }
  return best?.[0]
}
