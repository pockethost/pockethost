import { createHmac, timingSafeEqual } from 'crypto'
import { ARCHIVED_SUSPENSION_PREFIX } from '../common/instanceLimits'
import { fmtDate } from './backupIcebox'

/**
 * An instance can be archived by hand (`edge archive instance`, e.g. a fair-use case): suspended, its folder moved to
 * object storage, restored with `edge archive restore`. Nothing archives instances automatically (inactivity archiving
 * was discontinued, Ben, 2026-12-20). The archived state lives entirely in `instances.suspension` (prefix below) and
 * the archive location is derived from the instance id, so no schema change is needed.
 */

export const ARCHIVE_DEFAULTS = {
  /** How long the signed download link works and the date the suspension names. Nothing deletes archives on its own. */
  retentionDays: 180,
} as const

export const mkArchivedSuspension = (restoreBy: Date) =>
  `${ARCHIVED_SUSPENSION_PREFIX} This instance was archived by PocketHost support. ` +
  `Contact support before ${fmtDate(restoreBy)} to restore it.`

/*
 * Suspension history. A new reason goes on top and earlier reasons are kept below it, so
 * archiving an already-suspended instance keeps the operator's original reason, and a
 * restore pops back to it (the instance stays suspended for the original reason).
 */

export const SUSPENSION_HISTORY_SEPARATOR = `\n\nPreviously: `

export const pushSuspension = (reason: string, previous: string | undefined | null) =>
  previous ? `${reason}${SUSPENSION_HISTORY_SEPARATOR}${previous}` : reason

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

/* Signed download links. Presigned S3 URLs top out at 7 days, so emails carry a link
 * to our own endpoint, which checks this signature and redirects to a short-lived
 * presigned URL. */

const sign = (instanceId: string, expSec: number, secret: string) =>
  createHmac(`sha256`, secret).update(`archive:${instanceId}:${expSec}`).digest(`base64url`)

export const mkArchiveDownloadUrl = (origin: string, instanceId: string, expSec: number, secret: string) => {
  if (!secret) throw new Error(`Archive link secret is not configured`)
  const url = new URL(`/_ph/archive/${instanceId}`, origin)
  url.searchParams.set(`exp`, String(expSec))
  url.searchParams.set(`sig`, sign(instanceId, expSec, secret))
  return url.toString()
}

export type ArchiveLinkCheck = { ok: true } | { ok: false; status: 400 | 403 | 410; reason: string }

export const verifyArchiveLink = (
  instanceId: string,
  expRaw: unknown,
  sigRaw: unknown,
  secret: string,
  nowMs: number
): ArchiveLinkCheck => {
  if (!secret) return { ok: false, status: 403, reason: `link signing is not configured` }
  if (!/^[a-z0-9]{15}$/.test(instanceId)) return { ok: false, status: 400, reason: `bad instance id` }
  if (typeof expRaw !== `string` || typeof sigRaw !== `string` || !/^\d+$/.test(expRaw)) {
    return { ok: false, status: 400, reason: `malformed link` }
  }
  const expSec = Number(expRaw)
  const expected = Buffer.from(sign(instanceId, expSec, secret))
  const given = Buffer.from(sigRaw)
  if (expected.length !== given.length || !timingSafeEqual(expected, given)) {
    return { ok: false, status: 403, reason: `invalid signature` }
  }
  if (nowMs > expSec * 1000) return { ok: false, status: 410, reason: `link expired` }
  return { ok: true }
}
