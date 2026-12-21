import { describe, expect, it } from 'vitest'
import { COPY_STALL_MS, anyLegacy, copyStalled, instancesToMove, moveCopyState } from './regionMove'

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

  it('reads where the wizard copy stands', () => {
    expect(moveCopyState('', undefined, true)).toBe('none')
    expect(moveCopyState('c1', undefined, false)).toBe('loading')
    expect(moveCopyState('c1', undefined, true)).toBe('gone')
    expect(moveCopyState('c1', { duplicateStatus: 'copying' }, true)).toBe('copying')
    expect(moveCopyState('c1', { duplicateStatus: 'ready' }, true)).toBe('ready')
    expect(moveCopyState('c1', { duplicateStatus: 'failed' }, true)).toBe('failed')
    expect(moveCopyState('c1', { duplicateStatus: '' }, true)).toBe('unknown')
    expect(moveCopyState('c1', { duplicateStatus: 'paused' }, true)).toBe('unknown')
  })

  it('offers Start over once a copy has been copying a long time', () => {
    const created = '2026-12-21 08:00:00.000Z'
    const t = Date.parse('2026-12-21T08:00:00.000Z')
    expect(copyStalled(created, t + 60_000)).toBe(false)
    expect(copyStalled(created, t + COPY_STALL_MS + 1)).toBe(true)
    expect(copyStalled(undefined, t)).toBe(false)
    expect(copyStalled('nonsense', t)).toBe(false)
  })
})
