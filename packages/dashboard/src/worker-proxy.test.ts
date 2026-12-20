import { describe, expect, it } from 'vitest'
import { MOTHERSHIP_URL, proxied } from './worker-proxy'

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

  it('leaves every other path to the assets', () => {
    expect(proxied(new Request('https://pockethost.io/'))).toBeNull()
    expect(proxied(new Request('https://pockethost.io/api/collections/users/records'))).toBeNull()
    expect(proxied(new Request('https://pockethost.io/docs'))).toBeNull()
  })
})
