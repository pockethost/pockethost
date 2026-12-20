import { execFileSync } from 'child_process'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'fs'
import { tmpdir } from 'os'
import { join } from 'path'
import { afterAll, describe, expect, it } from 'vitest'
import { deleteInstanceArchive, downloadInstanceArchive, listInstanceArchives } from './instanceArchiveStorage'

const hasTools = (() => {
  try {
    for (const bin of [`rclone`, `zstd`, `tar`]) execFileSync(`which`, [bin], { stdio: `ignore` })
    return true
  } catch {
    return false
  }
})()

describe.skipIf(!hasTools)(`instance archive storage (local rclone path)`, () => {
  const root = mkdtempSync(join(tmpdir(), `ph-archive-`))
  afterAll(() => rmSync(root, { recursive: true, force: true }))

  it(`lists, restores and deletes`, async () => {
    const id = `abcdefghijklmno`
    const src = join(root, `src`)
    const out = join(root, `out`)
    const remote = join(root, `remote`, `archive`)
    mkdirSync(join(src, id, `pb_data`), { recursive: true })
    mkdirSync(out)
    mkdirSync(remote, { recursive: true })
    const payload = Buffer.alloc(200_000, 7)
    writeFileSync(join(src, id, `pb_data`, `data.db`), payload)

    expect(await listInstanceArchives(remote)).toEqual([])

    // an archive as the old job wrote it: tar | zstd of the instance folder
    const tar = execFileSync(`tar`, [`-C`, src, `-cf`, `-`, id])
    writeFileSync(join(remote, `${id}.tar.zst`), execFileSync(`zstd`, [`-q`, `-c`], { input: tar }))

    expect((await listInstanceArchives(remote)).map((a) => a.name)).toEqual([`${id}.tar.zst`])

    await downloadInstanceArchive(remote, id, out)
    expect(readFileSync(join(out, id, `pb_data`, `data.db`))).toEqual(payload)

    await deleteInstanceArchive(remote, id)
    expect(await listInstanceArchives(remote)).toEqual([])
  }, 30_000) // shells out to rclone several times; over 5 s when the whole suite runs in parallel
})
