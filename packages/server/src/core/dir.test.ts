import { mkdirSync, mkdtempSync, readdirSync, rmSync, symlinkSync, writeFileSync } from 'fs'
import { tmpdir } from 'os'
import { join } from 'path'
import { afterAll, describe, expect, it, vi } from 'vitest'

const instances = mkdtempSync(join(tmpdir(), `ph-instances-`))
vi.mock('../constants', () => ({ mkInstanceDataPath: (...path: string[]) => join(instances, ...path) }))

const { dirHasAnyFile, ensureInstanceDirectoryStructure } = await import('./dir')

describe(`dirHasAnyFile`, () => {
  const root = mkdtempSync(join(tmpdir(), `ph-dir-`))
  afterAll(() => rmSync(root, { recursive: true, force: true }))

  it(`treats a tree of empty folders as empty`, () => {
    const skeleton = join(root, `skeleton`)
    for (const d of [`pb_data`, `pb_hooks`, `logs`]) mkdirSync(join(skeleton, d), { recursive: true })
    expect(dirHasAnyFile(skeleton)).toBe(false)
    expect(dirHasAnyFile(join(root, `missing`))).toBe(false)
  })
  it(`finds nested files`, () => {
    const full = join(root, `full`)
    mkdirSync(join(full, `pb_data`, `storage`, `x`), { recursive: true })
    writeFileSync(join(full, `pb_data`, `storage`, `x`, `f.bin`), `1`)
    expect(dirHasAnyFile(full)).toBe(true)
  })
})

describe(`ensureInstanceDirectoryStructure`, () => {
  const logger = { dbg: () => {} } as any
  const all = [`logs`, `pb_data`, `pb_hooks`, `pb_migrations`, `pb_public`]
  afterAll(() => rmSync(instances, { recursive: true, force: true }))

  it(`makes the missing folders`, () => {
    ensureInstanceDirectoryStructure(`new1`, logger)
    ensureInstanceDirectoryStructure(`new1`, logger)
    expect(readdirSync(join(instances, `new1`)).sort()).toEqual(all)
  })
  it(`leaves a link in place of a folder alone, wherever it points`, () => {
    mkdirSync(join(instances, `linked1`))
    mkdirSync(join(instances, `elsewhere`))
    symlinkSync(`../elsewhere/none`, join(instances, `linked1`, `pb_public`))
    ensureInstanceDirectoryStructure(`linked1`, logger)
    expect(readdirSync(join(instances, `elsewhere`))).toEqual([])
    expect(readdirSync(join(instances, `linked1`)).sort()).toEqual(all)
  })
})
