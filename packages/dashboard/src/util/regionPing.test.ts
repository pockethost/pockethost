import { describe, expect, it, vi } from 'vitest'

vi.mock('$src/lib/appEnv', () => ({ PUBLIC_APEX_DOMAIN: 'pockethost.io' }))

import { fastestRegion, pingRegion, regionProbeUrl } from './regionPing'

describe('region ping', () => {
  it('probes the region host directly', () => {
    expect(regionProbeUrl('fra')).toBe('https://ping-fra.pockethost.io/_api/daemon/health')
  })

  it('picks the lowest latency and skips regions that did not answer', () => {
    expect(fastestRegion({ sfo: 40, fra: undefined, lax: 12 })).toBe('lax')
    expect(fastestRegion({ fra: undefined })).toBeUndefined()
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
