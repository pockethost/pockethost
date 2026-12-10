import { describe, expect, it, vi } from 'vitest'

vi.mock('$src/lib/appEnv', () => ({ PUBLIC_APEX_DOMAIN: 'pockethost.io' }))

import { createLatencyWindow, fastestRegion, pingRegion, regionProbeUrl, stickyFastest } from './regionPing'

describe('region ping', () => {
  it('probes the region host directly', () => {
    expect(regionProbeUrl('fra')).toBe('https://ping-fra.pockethost.io/_api/daemon/health')
  })

  it('picks the lowest latency and skips regions that did not answer', () => {
    expect(fastestRegion({ sfo: 40, fra: undefined, lax: 12 })).toBe('lax')
    expect(fastestRegion({ fra: undefined })).toBeUndefined()
  })

  it('averages the last pings and drops the first, which pays for the connection', () => {
    const w = createLatencyWindow(3)
    expect(w.add('sfo', 500)).toBeUndefined()
    expect(w.add('sfo', 30)).toBe(30)
    expect(w.add('sfo', undefined)).toBe(30)
    w.add('sfo', 40)
    w.add('sfo', 50)
    expect(w.add('sfo', 60)).toBe(50)
  })

  it('keeps the current fastest region unless another clearly beats it', () => {
    expect(stickyFastest({ sfo: 36, sjc: 34 }, 'sfo')).toBe('sfo')
    expect(stickyFastest({ sfo: 50, sjc: 34 }, 'sfo')).toBe('sjc')
    expect(stickyFastest({ sfo: undefined, sjc: 34 }, 'sfo')).toBe('sjc')
    expect(stickyFastest({ sfo: 36, sjc: 34 }, undefined)).toBe('sjc')
  })

  it('reports no latency when the request fails', async () => {
    vi.stubGlobal('fetch', async () => {
      throw new TypeError('network')
    })
    expect(await pingRegion('fra')).toBeUndefined()
    vi.stubGlobal('fetch', async () => new Response(null))
    expect(await pingRegion('fra')).toBeTypeOf('number')
    vi.unstubAllGlobals()
  })
})
