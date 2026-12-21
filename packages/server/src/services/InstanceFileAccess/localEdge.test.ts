import { describe, expect, it } from 'vitest'
import { instanceOnEdge } from './localEdge'

describe('instanceOnEdge', () => {
  const sfo = 'uhismoj89nhwvel'

  it('counts an instance with no edge as local', () => {
    expect(instanceOnEdge({}, sfo)).toBe(true)
    expect(instanceOnEdge({ edge: '' }, sfo)).toBe(true)
  })

  it('counts an instance placed on this edge as local', () => {
    expect(instanceOnEdge({ edge: sfo }, sfo)).toBe(true)
  })

  it('does not count an instance moved to another edge', () => {
    expect(instanceOnEdge({ edge: 'zpqo0x51gtks8ub' }, sfo)).toBe(false)
  })
})
