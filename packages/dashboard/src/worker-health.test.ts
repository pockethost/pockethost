import { describe, expect, it } from 'vitest'
import { INSTANCE_HEALTH_PATH, instanceHealthAnswer } from './worker-health'
import { API_PREFIX } from './worker-proxy'

const ask = async (path: string, res: Response | Error = new Response('{}'), init?: RequestInit) => {
  const asked: { url: string; init?: RequestInit }[] = []
  const fetcher = (async (url: string, i?: RequestInit) => {
    asked.push({ url, init: i })
    if (res instanceof Error) throw res
    return res
  }) as typeof fetch
  return { answer: await instanceHealthAnswer(new Request(`https://pockethost.io${path}`, init), fetcher), asked }
}

describe('instance health in the pockethost.io worker', () => {
  it('is under the paths the worker runs first for', () => {
    expect(INSTANCE_HEALTH_PATH.startsWith(API_PREFIX)).toBe(true)
  })

  it('passes on the status and edge headers, and nothing else of the instance', async () => {
    const { answer, asked } = await ask(
      '/api/instance-health/my-app',
      new Response('<script>alert(1)</script>', {
        status: 200,
        headers: {
          'Content-Type': 'text/html',
          'Set-Cookie': 'a=b',
          'X-PocketHost-Origin-Name': 'fra-1',
          'X-PocketHost-Origin-Region': 'fra',
        },
      })
    )
    expect(asked[0]?.url).toBe('https://my-app.pockethost.io/api/health')
    expect(answer?.status).toBe(200)
    expect(answer?.headers.get('X-PocketHost-Origin-Region')).toBe('fra')
    expect(answer?.headers.get('X-PocketHost-Origin-Name')).toBe('fra-1')
    expect(answer?.headers.get('Set-Cookie')).toBeNull()
    expect(answer?.headers.get('Content-Type')).toBeNull()
    expect(await answer?.text()).toBe('')
  })

  it('sends none of the caller headers to the instance', async () => {
    const { asked } = await ask('/api/instance-health/my-app', undefined, { headers: { Authorization: 'token' } })
    expect(asked[0]?.init?.headers).toBeUndefined()
  })

  it('passes on a failure', async () => {
    expect((await ask('/api/instance-health/my-app', new Response('off', { status: 503 }))).answer?.status).toBe(503)
    expect((await ask('/api/instance-health/my-app', new TypeError('no route'))).answer?.status).toBe(502)
  })

  it('asks only for a single name under pockethost.io', async () => {
    for (const name of ['', 'a.b', 'evil.test%2F', 'a/b', 'a%40evil.test', 'x:80']) {
      const { answer, asked } = await ask(`/api/instance-health/${name}`)
      expect(answer?.status).toBe(404)
      expect(asked).toEqual([])
    }
  })

  it('leaves other requests to the mothership', async () => {
    expect((await ask('/api/health')).answer).toBeNull()
    expect((await ask('/api/instance/abc')).answer).toBeNull()
    expect((await ask('/api/instance-health/my-app', undefined, { method: 'POST' })).answer).toBeNull()
  })
})
