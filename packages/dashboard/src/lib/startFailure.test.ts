import type { DuplicateFindings, UntrustedInstanceLogFields } from '@pockethost/server/common'
import { describe, expect, it } from 'vitest'
import { findingForStartError, startError } from './startFailure'

const failed =
  "Instance failed to start: load hooks: registerHooks: failed to execute _helpers_a.pb.js:\n - ReferenceError: 'module' is not defined at pb_hooks/_helpers_a.pb.js:314:1"
const line = (message: string, time = '2026-12-22T02:12:12Z'): UntrustedInstanceLogFields => ({
  message,
  time,
  stream: 'stderr' as UntrustedInstanceLogFields['stream'],
})

describe('startError', () => {
  it('finds the newest start failure without the runtime prefixes', () => {
    expect(startError([line('booting'), line(failed)])).toBe(
      "failed to execute _helpers_a.pb.js:\n - ReferenceError: 'module' is not defined at pb_hooks/_helpers_a.pb.js:314:1"
    )
  })
  it('reads a JSON-encoded line', () => {
    expect(startError([line(JSON.stringify(failed))])).toContain("'module' is not defined")
  })
  it('ignores a failure older than since', () => {
    expect(startError([line(failed, '2026-12-22T02:00:00Z')], Date.parse('2026-12-22T02:10:00Z'))).toBe('')
  })
  it('is empty with no failure', () => {
    expect(startError([line('Server started')])).toBe('')
  })
})

describe('findingForStartError', () => {
  const report: DuplicateFindings = {
    checker: 'pockethost',
    from: '0.40.*',
    at: '2026-12-22T00:00:00Z',
    findings: [
      { id: 'auth-header-0.42', severity: 'check', what: '', fix: '', doc: '' },
      { id: 'hook-exports', severity: 'blocks', what: '', fix: '', doc: '', startErrors: ["'module' is not defined"] },
    ],
  }
  it('matches a finding by its start errors', () => {
    expect(findingForStartError(startError([line(failed)]), report)?.id).toBe('hook-exports')
  })
  it('finds nothing for an unknown error or no report', () => {
    expect(findingForStartError('boom', report)).toBeUndefined()
    expect(findingForStartError("'module' is not defined", null)).toBeUndefined()
  })
})
