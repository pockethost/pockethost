import { describe, expect, it } from 'vitest'
import { anyLegacy, instancesToMove } from './regionMove'

describe('regionMove', () => {
  it('lists sfo-2 instances by name, leaving out unfinished copies', () => {
    const list = [
      { id: '1', subdomain: 'b', version: '0.43.*', edge: 'sfo' },
      { id: '2', subdomain: 'a', version: '0.22.*', edge: 'sfo' },
      { id: '3', subdomain: 'c', version: '0.43.*', edge: 'sjc' },
      { id: '4', subdomain: 'd', version: '0.43.*', edge: 'sfo', duplicateStatus: 'copying' },
      { id: '5', subdomain: 'e', version: '0.43.*', edge: undefined },
    ]
    const moved = instancesToMove(list, (i) =>
      i.edge === 'sjc' ? false : i.edge === 'sfo' || !i.edge ? true : undefined
    )
    expect(moved.map((i) => i.id)).toEqual(['2', '1', '5'])
    expect(anyLegacy(moved)).toBe(true)
    expect(anyLegacy(moved.filter((i) => i.id !== '2'))).toBe(false)
  })
})
