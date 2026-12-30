import { describe, expect, it } from 'vitest'
import { instanceHealthAnswer } from '../worker-health'
import { instanceHealth } from './instanceHealth'

const DASHBOARD = 'https://pockethost.io'
const REGION = 'X-PocketHost-Origin-Region'

type Instance = { status: number; region?: string; origins?: string[]; body?: string }

/** An edge's answer: with an origin list, only a listed origin gets Access-Control-Allow-Origin (ext/edge/cors.go). */
const edgeAnswer = (i: Instance, origin?: string) => {
  const headers = new Headers({ 'Access-Control-Expose-Headers': REGION })
  if (i.region) headers.set(REGION, i.region)
  if (!i.origins) headers.set('Access-Control-Allow-Origin', '*')
  else if (origin && i.origins.includes(origin)) headers.set('Access-Control-Allow-Origin', origin)
  return new Response(i.body ?? '{}', { status: i.status, headers })
}

/**
 * The dashboard page's fetch, as a browser does it: a cross-origin answer without Access-Control-Allow-Origin rejects
 * with a TypeError. pockethost.io/api/* goes to the Worker, whose own fetch has no such rule.
 */
const browser = (instances: Record<string, Instance>) => {
  const asked: string[] = []
  const instanceFor = (url: string) => instances[new URL(url).hostname.split('.')[0]!]
  const fetcher = (async (input: string) => {
    asked.push(input)
    if (new URL(input).origin === DASHBOARD) {
      const worker = (async (url: string) => {
        const i = instanceFor(url)
        if (!i) throw new TypeError('no such host')
        return edgeAnswer(i)
      }) as typeof fetch
      return (await instanceHealthAnswer(new Request(input), worker))!
    }
    const i = instanceFor(input)
    const res = i && edgeAnswer(i, DASHBOARD)
    if (!res?.headers.get('Access-Control-Allow-Origin')) throw new TypeError('Failed to fetch')
    return res
  }) as typeof fetch
  return { fetcher, asked }
}

const health = (i: Instance) => {
  const b = browser({ copy: i })
  return { asked: b.asked, res: instanceHealth('copy', 1000, b.fetcher) }
}

describe('instanceHealth', () => {
  it('asks only the instance when its answer can be read', async () => {
    const { res, asked } = health({ status: 200, region: 'fra' })
    expect((await res).ok).toBe(true)
    expect((await res).headers.get(REGION)).toBe('fra')
    expect(asked).toEqual(['https://copy.pockethost.io/api/health'])
  })

  it('sees a running copy whose list leaves out the dashboard, and its region', async () => {
    const copy = { status: 200, region: 'fra', origins: ['https://app.example.com'] }
    // what the wizard did before: the running copy looks like nothing is there
    await expect(browser({ copy }).fetcher('https://copy.pockethost.io/api/health')).rejects.toThrow(TypeError)

    const { res, asked } = health(copy)
    expect((await res).ok).toBe(true)
    expect((await res).headers.get(REGION)).toBe('fra')
    expect(asked).toHaveLength(2)
  })

  it('does not ask twice when the list has the dashboard', async () => {
    const { res, asked } = health({ status: 200, region: 'fra', origins: [DASHBOARD] })
    expect((await res).ok).toBe(true)
    expect(asked).toHaveLength(1)
  })

  it.each([undefined, ['https://app.example.com']])(
    'is not ok for a copy that did not start (list %s)',
    async (origins) => {
      const { res } = health({ status: 503, region: 'fra', origins })
      expect((await res).ok).toBe(false)
      expect((await res).status).toBe(503)
    }
  )

  it('reports the region that answered, not the one that was wanted', async () => {
    const { res } = health({ status: 200, region: 'sfo', origins: ['https://app.example.com'] })
    expect((await res).headers.get(REGION)).toBe('sfo')
  })

  it('is not ok when nothing answers', async () => {
    const res = await instanceHealth('gone', 1000, browser({}).fetcher)
    expect(res.ok).toBe(false)
  })

  it('does not ask again after a timeout', async () => {
    const asked: string[] = []
    const slow = (async (url: string) => {
      asked.push(url)
      throw new DOMException('timed out', 'TimeoutError')
    }) as unknown as typeof fetch
    await expect(instanceHealth('copy', 1000, slow)).rejects.toThrow('timed out')
    expect(asked).toHaveLength(1)
  })
})
