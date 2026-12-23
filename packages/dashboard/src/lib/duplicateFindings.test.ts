import type { DuplicateFinding, DuplicateFindings } from '@pockethost/server/common'
import { describe, expect, it } from 'vitest'
import { findingsState, findingWhere, isOutgoing, moreCount, sortedFindings } from './duplicateFindings'

const f = (id: string, severity: 'blocks' | 'check', file?: string, line?: number): DuplicateFinding => ({
  id,
  severity,
  file,
  line,
  what: '',
  fix: '',
  doc: `https://pocketone.dev/docs/guides/move-checks#${id}`,
})
const report = (findings: DuplicateFinding[], extra: Partial<DuplicateFindings> = {}): DuplicateFindings => ({
  checker: 'pockethost',
  from: '0.22.10',
  at: '2026-12-19T00:00:00Z',
  findings,
  ...extra,
})

describe('findingsState', () => {
  it('reads the report', () => {
    expect(findingsState(undefined)).toBe('none')
    expect(findingsState({ duplicateFindings: null })).toBe('none')
    expect(findingsState({ duplicateFindings: report([]) })).toBe('clear')
    expect(findingsState({ duplicateFindings: report([f('auth-header-0.42', 'check')]) })).toBe('check')
    expect(
      findingsState({ duplicateFindings: report([f('auth-header-0.42', 'check'), f('hooks-0.22-api', 'blocks')]) })
    ).toBe('blocks')
    expect(findingsState({ duplicateFindings: report([], { error: 'timed out' }) })).toBe('error')
    // a database the check couldn't read doesn't hide a blocking code finding
    expect(findingsState({ duplicateFindings: report([f('hooks-0.22-api', 'blocks')], { error: 'db' }) })).toBe(
      'blocks'
    )
    expect(
      findingsState({ duplicateFindings: report([f('hooks-0.22-api', 'blocks')]), duplicateCheck: 'requested' })
    ).toBe('checking')
  })
})

describe('helpers', () => {
  it('sorts blocking first and names where', () => {
    const r = report([f('a', 'check'), f('b', 'blocks', 'pb_hooks/main.pb.js', 3), f('c', 'blocks', 'package.json')])
    expect(sortedFindings(r).map((x) => x.id)).toEqual(['b', 'c', 'a'])
    expect(sortedFindings(r).map(findingWhere)).toEqual(['pb_hooks/main.pb.js:3', 'package.json', ''])
    expect([f('outgoing-calls', 'check'), f('egress-private', 'blocks')].map(isOutgoing)).toEqual([true, false])
    expect(moreCount(report([], { more: { a: 2, b: 3 } }))).toBe(5)
  })
})
