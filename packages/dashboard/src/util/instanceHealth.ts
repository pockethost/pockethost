import { APP_URL, PUBLIC_APEX_DOMAIN, PUBLIC_HTTP_PROTOCOL } from '../lib/appEnv'
import { INSTANCE_HEALTH_PATH } from '../worker-health'

/**
 * An instance's answer to GET /api/health, as the region move wizard reads it: the status, and the region that runs the
 * instance (X-PocketHost-Origin-Region). Rejects when there is no answer.
 *
 * The page asks the instance itself. An instance with a PH_CORS_ORIGINS list that leaves out the dashboard still
 * answers, but the browser won't show the page that answer: fetch fails with a TypeError, as if nothing was there. Then
 * pockethost.io's Worker asks instead (worker-health.ts) and passes on the status and the region.
 */
export const instanceHealth = async (
  subdomain: string,
  timeoutMs: number,
  fetcher: typeof fetch = fetch
): Promise<Response> => {
  const ask = (url: string) => fetcher(url, { cache: 'no-store', signal: AbortSignal.timeout(timeoutMs) })
  try {
    return await ask(`${PUBLIC_HTTP_PROTOCOL}//${subdomain}.${PUBLIC_APEX_DOMAIN}/api/health`)
  } catch (e) {
    if (!(e instanceof TypeError)) throw e // timed out: the instance had its chance to answer
    return ask(APP_URL(`${INSTANCE_HEALTH_PATH.slice(1)}${subdomain}`))
  }
}
