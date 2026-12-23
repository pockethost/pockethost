import { describe, expect, it } from 'vitest'
import { addressWords, allAddresses, orList, outgoingOf } from './outgoingAddresses'

describe('outgoing addresses', () => {
  it('collects what the edges report', () => {
    const a = outgoingOf([
      { outgoing_ipv4: '203.0.113.1', outgoing_ipv6: '2001:db8::1' },
      { outgoing_ipv4: '203.0.113.2', outgoing_ipv6: '' },
      { outgoing_ipv4: '203.0.113.1' },
      {},
    ])
    expect(a).toEqual({ ipv4: ['203.0.113.1', '203.0.113.2'], ipv6: ['2001:db8::1'] })
    expect(allAddresses(a)).toEqual(['203.0.113.1', '203.0.113.2', '2001:db8::1'])
    expect(allAddresses(undefined)).toEqual([])
  })
  it('words them by how many there are', () => {
    expect(orList([])).toBe('')
    expect(orList(['a'])).toBe('a')
    expect(orList(['a', 'b'])).toBe('a or b')
    expect(orList(['a', 'b', 'c'])).toBe('a, b or c')
    expect([1, 2, 3].map((n) => addressWords(n).add)).toEqual(['add it', 'add both', 'add all of them'])
  })
})
