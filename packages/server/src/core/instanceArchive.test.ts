import { describe, expect, it } from 'vitest'
import { isArchivedSuspension } from '../common/instanceLimits'
import { parseArchiveObjectName, popSuspension } from './instanceArchive'

describe(`suspension history`, () => {
  it(`pops an archive reason with nothing under it to no suspension`, () => {
    expect(popSuspension(`Archived: a`)).toBe(``)
  })
  it(`pops back one level`, () => {
    const s = `Archived: a\n\nPreviously: Fair use`
    expect(isArchivedSuspension(s)).toBe(true)
    expect(popSuspension(s)).toBe(`Fair use`)
  })
})

describe(`archive object names`, () => {
  it(`parses instance ids`, () => {
    expect(parseArchiveObjectName(`ayzy6urnmynwgzr.tar.zst`)).toBe(`ayzy6urnmynwgzr`)
    expect(parseArchiveObjectName(`ayzy6urnmynwgzr.tar.zst.partial`)).toBe(null)
    expect(parseArchiveObjectName(`../x.tar.zst`)).toBe(null)
  })
})
