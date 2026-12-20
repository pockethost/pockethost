import { describe, expect, it } from 'vitest'
import { isArchivedSuspension } from '../common/instanceLimits'
import {
  mkArchiveDownloadUrl,
  mkArchivedSuspension,
  parseArchiveObjectName,
  popSuspension,
  pushSuspension,
  verifyArchiveLink,
} from './instanceArchive'

const NOW = Date.parse(`2026-11-06T00:00:00Z`)

describe(`suspension text`, () => {
  it(`marks an archived instance with the prefix and the restore date`, () => {
    const s = mkArchivedSuspension(new Date(`2027-05-05T12:00:00Z`))
    expect(isArchivedSuspension(s)).toBe(true)
    expect(s).toContain(`archived by PocketHost support.`)
    expect(s).toContain(`Contact support before 2027-05-05`)
    expect(isArchivedSuspension(`Fair use violation`)).toBe(false)
    expect(isArchivedSuspension(``)).toBe(false)
  })
})

describe(`suspension history`, () => {
  it(`pushes onto an empty suspension without a separator`, () => {
    expect(pushSuspension(`Archived: a`, ``)).toBe(`Archived: a`)
    expect(popSuspension(`Archived: a`)).toBe(``)
  })
  it(`stacks reasons newest first and pops back one level`, () => {
    const once = pushSuspension(`Archived: a`, `Fair use`)
    expect(once.startsWith(`Archived: a`)).toBe(true)
    expect(popSuspension(once)).toBe(`Fair use`)
    const twice = pushSuspension(`Archived: expired`, once)
    expect(isArchivedSuspension(twice)).toBe(true)
    expect(popSuspension(twice)).toBe(once)
    expect(popSuspension(popSuspension(twice))).toBe(`Fair use`)
  })
})

describe(`archive object names`, () => {
  it(`parses instance ids`, () => {
    expect(parseArchiveObjectName(`ayzy6urnmynwgzr.tar.zst`)).toBe(`ayzy6urnmynwgzr`)
    expect(parseArchiveObjectName(`ayzy6urnmynwgzr.tar.zst.partial`)).toBe(null)
    expect(parseArchiveObjectName(`../x.tar.zst`)).toBe(null)
  })
})

describe(`signed download links`, () => {
  const secret = `s3cret`
  const id = `ayzy6urnmynwgzr`
  const exp = Math.floor(NOW / 1000) + 3600
  const parse = (u: string) => {
    const url = new URL(u)
    return { exp: url.searchParams.get(`exp`), sig: url.searchParams.get(`sig`), path: url.pathname }
  }

  it(`round-trips`, () => {
    const { exp: e, sig, path } = parse(mkArchiveDownloadUrl(`https://x.example`, id, exp, secret))
    expect(path).toBe(`/_ph/archive/${id}`)
    expect(verifyArchiveLink(id, e, sig, secret, NOW)).toEqual({ ok: true })
  })
  it(`rejects tampering`, () => {
    const { exp: e, sig } = parse(mkArchiveDownloadUrl(`https://x.example`, id, exp, secret))
    expect(verifyArchiveLink(`zzzzzzzzzzzzzzz`, e, sig, secret, NOW)).toMatchObject({ ok: false, status: 403 })
    expect(verifyArchiveLink(id, String(exp + 1), sig, secret, NOW)).toMatchObject({ ok: false, status: 403 })
    expect(verifyArchiveLink(id, e, sig, `other`, NOW)).toMatchObject({ ok: false, status: 403 })
  })
  it(`rejects expired and malformed links`, () => {
    const { exp: e, sig } = parse(mkArchiveDownloadUrl(`https://x.example`, id, exp, secret))
    expect(verifyArchiveLink(id, e, sig, secret, NOW + 2 * 3600 * 1000)).toMatchObject({ ok: false, status: 410 })
    expect(verifyArchiveLink(id, undefined, sig, secret, NOW)).toMatchObject({ ok: false, status: 400 })
    expect(verifyArchiveLink(`../etc`, e, sig, secret, NOW)).toMatchObject({ ok: false, status: 400 })
  })
  it(`refuses to sign or verify without a secret`, () => {
    expect(() => mkArchiveDownloadUrl(`https://x.example`, id, exp, ``)).toThrow()
    expect(verifyArchiveLink(id, String(exp), `x`, ``, NOW)).toMatchObject({ ok: false, status: 403 })
  })
})
