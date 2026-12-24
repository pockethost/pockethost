import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import { MOTHERSHIP_URL, PROXIED_PATHS, PROXIED_PREFIXES, proxied } from './worker-proxy'

describe('pockethost.io worker', () => {
  it('proxies an unsubscribe GET with its query string', () => {
    const p = proxied(new Request('https://pockethost.io/api/_c/mail.suppression/v1/unsubscribe?t=a%2Bb.c'))
    expect(p?.url).toBe(`${MOTHERSHIP_URL}/api/_c/mail.suppression/v1/unsubscribe?t=a%2Bb.c`)
    expect(p?.method).toBe('GET')
  })

  it('keeps a one-click POST a POST with its form body', async () => {
    const p = proxied(
      new Request('https://pockethost.io/api/_c/mail.suppression/v1/unsubscribe?t=x', {
        method: 'POST',
        headers: { 'content-type': 'application/x-www-form-urlencoded' },
        body: 'List-Unsubscribe=One-Click',
      })
    )
    expect(p?.method).toBe('POST')
    expect(p?.headers.get('content-type')).toBe('application/x-www-form-urlencoded')
    expect(await p?.text()).toBe('List-Unsubscribe=One-Click')
  })

  it('proxies the email settings page', () => {
    const p = proxied(new Request('https://pockethost.io/api/_c/mail.suppression/v1/manage?t=x'))
    expect(p?.url).toBe(`${MOTHERSHIP_URL}/api/_c/mail.suppression/v1/manage?t=x`)
  })

  it.each([
    ['/api/_c/billing/v1/webhook?provider=stripe', 'stripe-signature', 't=1,v1=abc'],
    ['/api/_c/mail.feedback.ses/v1/sns', 'x-amz-sns-message-type', 'Notification'],
  ])('passes a signed POST to %s through byte for byte', async (path, header, value) => {
    const body = new TextEncoder().encode('{ "a":1,\r\n  "b": "\u00e9 \\u00e9" }\n')
    const p = proxied(
      new Request(`https://pockethost.io${path}`, { method: 'POST', headers: { [header]: value }, body })
    )
    expect(p?.url).toBe(`${MOTHERSHIP_URL}${path}`)
    expect(p?.method).toBe('POST')
    expect(p?.headers.get(header)).toBe(value)
    expect(new Uint8Array(await p!.arrayBuffer())).toEqual(body)
  })

  it("proxies Billing's payment page", () => {
    const p = proxied(new Request('https://pockethost.io/api/_c/billing/v1/pay?checkout=x'))
    expect(p?.url).toBe(`${MOTHERSHIP_URL}/api/_c/billing/v1/pay?checkout=x`)
  })

  it('has every proxied path in run_worker_first', () => {
    const config = readFileSync(new URL('../wrangler.jsonc', import.meta.url), 'utf8')
    for (const path of [...PROXIED_PATHS, ...PROXIED_PREFIXES.map((p) => `${p}*`)])
      expect(config).toContain(`"${path}"`)
  })

  it('leaves every other path to the assets', () => {
    expect(proxied(new Request('https://pockethost.io/api/_c/billing/v1/processors'))).toBeNull()
    expect(proxied(new Request('https://pockethost.io/api/_c/billing/v1/webhooks'))).toBeNull()
    expect(proxied(new Request('https://pockethost.io/'))).toBeNull()
    expect(proxied(new Request('https://pockethost.io/api/collections/users/records'))).toBeNull()
    expect(proxied(new Request('https://pockethost.io/docs'))).toBeNull()
  })
})
