// Paths pockethost.io proxies to the mothership (see worker.ts). A module of its own: a Worker's main module may
// export only handlers.

export const MOTHERSHIP_URL = 'https://mothership.pockethost.io'

export const PROXIED_PREFIXES = ['/api/_c/mail.suppression/']

// The mothership's Application URL is https://pockethost.io, so the addresses it gives Stripe and Amazon SNS, and
// Billing's payment page, start there too. Exact paths: the rest of Billing's API stays off this host.
export const PROXIED_PATHS = [
  '/api/_c/billing/v1/pay',
  '/api/_c/billing/v1/webhook',
  '/api/_c/mail.feedback.ses/v1/sns',
]

// proxied is the mothership request for req, or null when req isn't on a proxied path.
export const proxied = (req: Request, target = MOTHERSHIP_URL): Request | null => {
  const url = new URL(req.url)
  if (!PROXIED_PATHS.includes(url.pathname) && !PROXIED_PREFIXES.some((p) => url.pathname.startsWith(p))) return null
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
