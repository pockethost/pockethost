// Paths pockethost.io proxies to the mothership (see worker.ts). A module of its own: a Worker's main module may
// export only handlers.

export const MOTHERSHIP_URL = 'https://mothership.pockethost.io'

export const PROXIED_PREFIXES = ['/api/_c/mail.suppression/']

// proxied is the mothership request for req, or null when req isn't on a proxied path.
export const proxied = (req: Request, target = MOTHERSHIP_URL): Request | null => {
  const url = new URL(req.url)
  if (!PROXIED_PREFIXES.some((p) => url.pathname.startsWith(p))) return null
  const to = new URL(url.pathname + url.search, target)
  return new Request(to, {
    method: req.method,
    headers: req.headers,
    body: req.method === 'GET' || req.method === 'HEAD' ? undefined : req.body,
    redirect: 'manual',
    // @ts-expect-error duplex is required by undici (tests) for a streamed body; Workers ignore it
    duplex: 'half',
  })
}
