import type { DuplicateFinding, DuplicateFindings, InstanceFields } from '@pockethost/server/common'

/**
 * What the move checks (pocketone check, run by the copy's edge) say about a copy, for the move wizard and the
 * Duplicate page:
 *
 * - 'none': no report (a copy made before the checks shipped, or not a copy)
 * - 'checking': a check again is running
 * - 'blocks': at least one finding blocks: the copy isn't expected to work until it's changed
 * - 'check': only findings to look at
 * - 'clear': nothing found
 * - 'error': the check couldn't run (findings, if any, are only the part that ran)
 */
export type FindingsState = 'none' | 'checking' | 'blocks' | 'check' | 'clear' | 'error'

export const findingsState = (
  i: Pick<InstanceFields, 'duplicateFindings' | 'duplicateCheck'> | undefined
): FindingsState => {
  if (!i) return 'none'
  if (i.duplicateCheck === 'requested') return 'checking'
  const r = i.duplicateFindings
  if (!r || !Array.isArray(r.findings)) return 'none'
  if (r.findings.some((f) => f.severity === 'blocks')) return 'blocks'
  if (r.error) return 'error'
  if (r.findings.length > 0) return 'check'
  return 'clear'
}

/** Blocking findings first, then the rest, each in the order the check found them. */
export const sortedFindings = (r: DuplicateFindings | null | undefined): DuplicateFinding[] => {
  const all = r?.findings ?? []
  return [...all.filter((f) => f.severity === 'blocks'), ...all.filter((f) => f.severity !== 'blocks')]
}

/** "file:line", "file", or '' when the finding is about the database or the app as a whole. */
export const findingWhere = (f: DuplicateFinding) => (f.file ? (f.line ? `${f.file}:${f.line}` : f.file) : '')

/** Findings fixed in the copy's Admin rather than in its code (the copy has to run for that). */
export const fixedInAdmin = (f: DuplicateFinding) => f.id === 'json-1mb'

/** The services the copy connects to: only made for a copy that moved to another server. */
export const isOutgoing = (f: DuplicateFinding) => f.id === 'outgoing-calls'

/** How many findings were left out of the list, in all. */
export const moreCount = (r: DuplicateFindings | null | undefined) =>
  Object.values(r?.more ?? {}).reduce((a, b) => a + b, 0)
