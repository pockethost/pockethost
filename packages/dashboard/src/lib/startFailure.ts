import type { DuplicateFinding, DuplicateFindings, UntrustedInstanceLogFields } from '@pockethost/server/common'

/** What a region's edge writes to an instance's log when the instance can't start. */
const FAILED = 'Instance failed to start: '

/** A log line's text: the edge may send it JSON-encoded. */
const lineText = (message: string) => {
  try {
    const parsed = JSON.parse(message)
    return typeof parsed === 'string' ? parsed : message
  } catch {
    return message
  }
}

/**
 * The error in the newest "Instance failed to start" line of an instance's log, if it was written at or after since (ms
 * since the epoch, in the server's clock), without the runtime's own prefixes. '' when there is none since then.
 */
export const startError = (logs: UntrustedInstanceLogFields[], since = 0): string => {
  for (let i = logs.length - 1; i >= 0; i--) {
    const text = lineText(logs[i]?.message ?? '')
    const at = text.indexOf(FAILED)
    if (at < 0) continue
    const t = Date.parse(logs[i]?.time ?? '')
    if (since && !Number.isNaN(t) && t < since) return ''
    return text
      .slice(at + FAILED.length)
      .replace(/^load hooks: /, '')
      .replace(/^registerHooks: /, '')
      .trim()
  }
  return ''
}

/** The move check finding that names this start error as its cause, if any. */
export const findingForStartError = (
  error: string,
  report: DuplicateFindings | null | undefined
): DuplicateFinding | undefined =>
  error ? report?.findings?.find((f) => f.startErrors?.some((s) => error.includes(s))) : undefined
