/**
 * Inactivity archiving is discontinued (2026-12-20). What is left here reads the archives it made, so they can be
 * restored: an archived instance has `instances.suspension` starting with `Archived:` (isArchivedSuspension) and its
 * folder at `<remote>/<id>.tar.zst`.
 */

export const MS_PER_DAY = 86_400_000

export const fmtDate = (d: Date) => d.toISOString().slice(0, 10)

/*
 * Suspension history. The archive job put its reason on top of any earlier one, separated by the line below, so a
 * restore pops back to the earlier reason (the instance stays suspended for it).
 */

export const SUSPENSION_HISTORY_SEPARATOR = `\n\nPreviously: `

export const popSuspension = (suspension: string | undefined | null) => {
  const s = suspension ?? ``
  const i = s.indexOf(SUSPENSION_HISTORY_SEPARATOR)
  return i === -1 ? `` : s.slice(i + SUSPENSION_HISTORY_SEPARATOR.length)
}

export const archiveObjectName = (instanceId: string) => `${instanceId}.tar.zst`

export const parseArchiveObjectName = (name: string): string | null => {
  const match = /^([a-z0-9]{15})\.tar\.zst$/.exec(name)
  return match?.[1] ?? null
}
