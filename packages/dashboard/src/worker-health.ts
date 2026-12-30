// GET pockethost.io/api/instance-health/<name>: asks <name>.pockethost.io/api/health from the Worker and passes on the
// status and the edge headers. The region move wizard uses it for an instance whose PH_CORS_ORIGINS list keeps the
// browser from showing the dashboard the instance's own answer (util/instanceHealth.ts). It tells a caller nothing
// they couldn't get by requesting the instance's public health URL themselves.

export const INSTANCE_HEALTH_PATH = '/api/instance-health/'

export const INSTANCE_DOMAIN = 'pockethost.io'

/** Which edge the request entered at and which one runs the instance (HeaderEdgeName and the rest in edge/route.go). */
const EDGE_HEADERS = [
  'X-PocketHost-Edge-Name',
  'X-PocketHost-Edge-Region',
  'X-PocketHost-Origin-Name',
  'X-PocketHost-Origin-Region',
]

const TIMEOUT_MS = 15_000

const answer = (status: number, from?: Headers) => {
  const headers = new Headers({
    'Cache-Control': 'no-store',
    // a dashboard dev server is on another origin
    'Access-Control-Allow-Origin': '*',
    'Access-Control-Expose-Headers': EDGE_HEADERS.join(', '),
  })
  for (const h of EDGE_HEADERS) {
    const v = from?.get(h)
    if (v) headers.set(h, v)
  }
  return new Response(null, { status, headers })
}

/**
 * The answer to an instance health request, or null when req isn't one. The instance's body is never passed on: it's
 * the customer's content, and this response is on pockethost.io.
 */
export const instanceHealthAnswer = async (req: Request, fetcher: typeof fetch = fetch): Promise<Response | null> => {
  const { pathname } = new URL(req.url)
  if (req.method !== 'GET' || !pathname.startsWith(INSTANCE_HEALTH_PATH)) return null
  const name = pathname.slice(INSTANCE_HEALTH_PATH.length)
  if (!/^[a-z0-9-]{1,63}$/i.test(name)) return answer(404)
  try {
    const res = await fetcher(`https://${name}.${INSTANCE_DOMAIN}/api/health`, {
      cache: 'no-store',
      redirect: 'manual',
      signal: AbortSignal.timeout(TIMEOUT_MS),
    })
    await res.body?.cancel()
    return answer(res.status, res.headers)
  } catch {
    return answer(502)
  }
}
