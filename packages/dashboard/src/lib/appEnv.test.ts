import { describe, expect, it } from 'vitest'
import { instanceProtocol } from './appEnv'

describe('instanceProtocol', () => {
  it('uses https for instances when the dashboard runs on plain http (local dev against the live backend)', () => {
    expect(instanceProtocol('http:', 'https:')).toBe('https:')
  })

  it('uses https on an https dashboard page', () => {
    expect(instanceProtocol('https:', 'https:')).toBe('https:')
    expect(instanceProtocol('https:', 'http:')).toBe('https:')
  })

  it('uses http only when configured for it (a local stack without TLS)', () => {
    expect(instanceProtocol('http:', 'http:')).toBe('http:')
  })

  it('uses the configured protocol outside the browser', () => {
    expect(instanceProtocol(undefined, 'https:')).toBe('https:')
  })
})
