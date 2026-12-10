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

/**
 * The last `size` pings per region, averaged. The first ping to each region pays for DNS, TCP and TLS on its own host,
 * so it is dropped.
 */
export const createLatencyWindow = (size = 10) => {
  const samples: Record<string, number[]> = {}
  const warm = new Set<string>()
  return {
    /** Records one ping (undefined = failed, ignored) and returns the region's current average. */
    add(region: string, ms: number | undefined): number | undefined {
      if (ms !== undefined) {
        if (!warm.has(region)) warm.add(region)
        else {
          const list = (samples[region] ??= [])
          list.push(ms)
          if (list.length > size) list.shift()
        }
      }
      return this.average(region)
    },
    average(region: string): number | undefined {
      const list = samples[region]
      if (!list?.length) return undefined
      return Math.round(list.reduce((a, b) => a + b, 0) / list.length)
    },
  }
}

/** The region with the lowest latency, or undefined when none answered. */
export const fastestRegion = (latency: Record<string, number | undefined>): string | undefined => {
  let best: [string, number] | undefined
  for (const [id, ms] of Object.entries(latency)) {
    if (ms !== undefined && (!best || ms < best[1])) best = [id, ms]
  }
  return best?.[0]
}

/**
 * Like fastestRegion, but keeps `current` unless another region beats it by more than `margin` (a fraction), so near
 * ties (sfo and sjc) don't flip back and forth.
 */
export const stickyFastest = (
  latency: Record<string, number | undefined>,
  current: string | undefined,
  margin = 0.1
): string | undefined => {
  const best = fastestRegion(latency)
  const held = current === undefined ? undefined : latency[current]
  if (best === undefined || held === undefined) return best
  return latency[best]! < held * (1 - margin) ? best : current
}
