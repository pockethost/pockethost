import { execFileSync } from 'child_process'
import {
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  renameSync,
  rmSync,
  symlinkSync,
  unlinkSync,
  writeFileSync,
} from 'fs'
import { tmpdir } from 'os'
import { join } from 'path'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const root = mkdtempSync(join(tmpdir(), 'vfs-paths-'))

vi.mock('@', () => ({ ensureInstanceDirectoryStructure: () => {} }))
vi.mock('../../constants', () => ({ INSTANCES_ROOT: () => root }))

const { InstanceVfs } = await import('./InstanceVfs')

const user = 'user1'
const mine = { id: 'mine1', subdomain: 'mine', edge: '', power: true, suspension: '', updated: '2026-12-20' }
const client = {
  collection: (name: string) => ({
    getFullList: async () => [mine],
    getFirstListItem: async () => (name === 'instance_owners' ? { user, expand: { user: { suspension: '' } } } : mine),
  }),
}
const log: any = { create: () => log, breadcrumb: () => log, dbg: () => {}, error: () => {} }
const mkVfs = () => new InstanceVfs(client as any, log, { userId: user, instanceIds: null })

const home = join(root, 'mine1')
const pub = join(home, 'pb_public')
const other = join(root, 'other1')
const otherFile = join(other, 'pb_data', 'data.db')

const readAll = async (path: string) => {
  const { stream } = await mkVfs().read(path)
  let out = ''
  for await (const chunk of stream) out += chunk
  return out
}
const writeAll = async (path: string, text: string, options?: { append?: boolean; start?: number }) => {
  const { stream } = await mkVfs().write(path, options)
  await new Promise<void>((resolve, reject) => {
    stream.on('close', () => resolve())
    stream.on('error', reject)
    stream.end(text)
  })
}
const openRead = async (path: string, mode = 'r') => {
  const fh = await mkVfs().open(path, mode)
  try {
    return await fh.readFile('utf8')
  } finally {
    await fh.close()
  }
}

beforeEach(() => {
  rmSync(home, { recursive: true, force: true })
  rmSync(other, { recursive: true, force: true })
  mkdirSync(join(pub, 'sub'), { recursive: true })
  mkdirSync(join(home, 'pb_data'), { recursive: true })
  mkdirSync(join(other, 'pb_data'), { recursive: true })
  writeFileSync(join(pub, 'own.txt'), 'own')
  writeFileSync(join(home, 'pb_data', 'data.db'), 'my data')
  writeFileSync(otherFile, 'other')
  mine.power = true
})

describe('InstanceVfs file operations', () => {
  it('reads, writes and appends, also from an offset', async () => {
    await writeAll('/mine/pb_public/new.txt', 'hello')
    expect(await readAll('/mine/pb_public/new.txt')).toBe('hello')
    await writeAll('/mine/pb_public/new.txt', ' there', { append: true })
    expect(await openRead('/mine/pb_public/new.txt')).toBe('hello there')
    await writeAll('/mine/pb_public/new.txt', 'x')
    expect(readFileSync(join(pub, 'new.txt'), 'utf8')).toBe('x')
    await writeAll('/mine/pb_public/new.txt', 'yz', { start: 2 })
    expect(readFileSync(join(pub, 'new.txt'), 'utf8')).toBe('\0\0yz')
    const { stream } = await mkVfs().read('/mine/pb_public/new.txt', { start: 3 })
    let tail = ''
    for await (const chunk of stream) tail += chunk
    expect(tail).toBe('z')
  })

  it('opens with each SFTP mode', async () => {
    const vfs = mkVfs()
    const w = await vfs.open('/mine/pb_public/m.txt', 'w')
    await w.write(Buffer.from('abc'), 0, 3, 0)
    await w.close()
    await expect(vfs.open('/mine/pb_public/m.txt', 'wx')).rejects.toThrow(/EEXIST/)
    const rw = await vfs.open('/mine/pb_public/m.txt', 'r+')
    await rw.write(Buffer.from('X'), 0, 1, 1)
    await rw.close()
    expect(await openRead('/mine/pb_public/m.txt')).toBe('aXc')
    const a = await vfs.open('/mine/pb_public/m.txt', 'a')
    await a.appendFile('d')
    await a.close()
    expect(await openRead('/mine/pb_public/m.txt')).toBe('aXcd')
  })

  it('makes nested folders, renames, lists and deletes', async () => {
    const vfs = mkVfs()
    await vfs.mkdir('/mine/pb_public/a/b/c')
    await vfs.mkdir('/mine/pb_public/a/b/c')
    await vfs.rename('/mine/pb_public/own.txt', '/mine/pb_public/a/b/c/moved.txt')
    expect((await vfs.list('/mine/pb_public/a/b/c')).map((e) => [e.name, e.isDirectory, e.size])).toEqual([
      ['moved.txt', false, 3],
    ])
    await vfs.delete('/mine/pb_public/a/b/c/moved.txt')
    await vfs.delete('/mine/pb_public/a/b/c')
    expect(readdirSync(join(pub, 'a', 'b'))).toEqual([])
    expect((await vfs.stat('/mine/pb_public/sub')).isDirectory).toBe(true)
    await expect(vfs.stat('/mine/pb_public/none')).rejects.toMatchObject({ code: 'ENOENT' })
    await expect(vfs.delete('/mine/pb_public/none')).rejects.toThrow(/no such file/)
  })

  it('changes directory only into directories', async () => {
    const vfs = mkVfs()
    expect(await vfs.chdir('/')).toBe('/')
    expect(await vfs.chdir('/mine/pb_public')).toBe('/mine/pb_public')
    expect(await vfs.chdir('sub')).toBe('/mine/pb_public/sub')
    await expect(vfs.chdir('/mine/pb_public/own.txt')).rejects.toThrow(/no such file/)
  })

  it('follows links that stay inside the instance', async () => {
    symlinkSync('own.txt', join(pub, 'alias.txt'))
    symlinkSync('../pb_public/sub', join(pub, 'subalias'))
    symlinkSync('subalias', join(pub, 'again'))
    expect(await readAll('/mine/pb_public/alias.txt')).toBe('own')
    await writeAll('/mine/pb_public/again/in.txt', 'in')
    expect(readFileSync(join(pub, 'sub', 'in.txt'), 'utf8')).toBe('in')
    expect((await mkVfs().list('/mine/pb_public')).map((e) => e.name).sort()).toEqual([
      'again',
      'alias.txt',
      'own.txt',
      'sub',
      'subalias',
    ])
  })
})

const links: [string, () => string][] = [
  ['a relative link', () => '../../other1'],
  ['an absolute link', () => other],
  [
    'a link to a link',
    () => {
      symlinkSync('../../other1', join(pub, 'hop'))
      return 'hop'
    },
  ],
  [
    'a link through a subfolder',
    () => {
      symlinkSync('../..', join(pub, 'sub', 'up'))
      return 'sub/up/../other1'
    },
  ],
]

describe.each(links)('InstanceVfs with %s out of the instance', (_name, target) => {
  beforeEach(() => symlinkSync(target(), join(pub, 'link')))

  const refused = /outside/
  const ops: [string, () => Promise<unknown>][] = [
    ['list', () => mkVfs().list('/mine/pb_public/link/pb_data')],
    ['stat', () => mkVfs().stat('/mine/pb_public/link/pb_data/data.db')],
    ['read', () => readAll('/mine/pb_public/link/pb_data/data.db')],
    ['open r', () => openRead('/mine/pb_public/link/pb_data/data.db')],
    ['open r+', () => openRead('/mine/pb_public/link/pb_data/data.db', 'r+')],
    ['open w', () => openRead('/mine/pb_public/link/pb_data/new.txt', 'w')],
    ['write', () => writeAll('/mine/pb_public/link/pb_data/data.db', 'changed')],
    ['append', () => writeAll('/mine/pb_public/link/pb_data/data.db', 'changed', { append: true })],
    ['write a new file', () => writeAll('/mine/pb_public/link/pb_data/new.txt', 'new')],
    ['delete', () => mkVfs().delete('/mine/pb_public/link/pb_data/data.db')],
    ['mkdir', () => mkVfs().mkdir('/mine/pb_public/link/pb_data/made/deep')],
    ['rename out', () => mkVfs().rename('/mine/pb_public/own.txt', '/mine/pb_public/link/pb_data/own.txt')],
    ['rename in', () => mkVfs().rename('/mine/pb_public/link/pb_data/data.db', '/mine/pb_public/got.db')],
  ]
  it.each(ops)('refuses %s', async (_op, run) => {
    await expect(run()).rejects.toThrow(refused)
    expect(readFileSync(otherFile, 'utf8')).toBe('other')
    expect(readdirSync(join(other, 'pb_data'))).toEqual(['data.db'])
    expect(readFileSync(join(pub, 'own.txt'), 'utf8')).toBe('own')
  })

  it('does not chdir into it, and leaves it out of listings', async () => {
    await expect(mkVfs().chdir('/mine/pb_public/link')).rejects.toThrow()
    expect((await mkVfs().list('/mine/pb_public')).map((e) => e.name)).not.toContain('link')
  })

  it('can delete or rename the link itself', async () => {
    await mkVfs().rename('/mine/pb_public/link', '/mine/pb_public/renamed')
    expect(lstatSync(join(pub, 'renamed')).isSymbolicLink()).toBe(true)
    await mkVfs().delete('/mine/pb_public/renamed')
    expect(() => lstatSync(join(pub, 'renamed'))).toThrow()
    expect(existsSync(otherFile)).toBe(true)
  })
})

describe('InstanceVfs edge cases', () => {
  it('gives the same answer for outside paths that exist and that do not', async () => {
    symlinkSync('../../other1/pb_data/data.db', join(pub, 'yes'))
    symlinkSync('../../other1/pb_data/none', join(pub, 'no'))
    symlinkSync('../../other1/none', join(pub, 'nodir'))
    for (const p of ['yes', 'no', 'nodir/x']) {
      await expect(mkVfs().stat(`/mine/pb_public/${p}`)).rejects.toThrow(/outside/)
      await expect(openRead(`/mine/pb_public/${p}`, 'w')).rejects.toThrow(/outside/)
    }
    expect(readdirSync(join(other, 'pb_data'))).toEqual(['data.db'])
  })

  it('stops at link loops', async () => {
    symlinkSync('b', join(pub, 'a'))
    symlinkSync('a', join(pub, 'b'))
    await expect(mkVfs().stat('/mine/pb_public/a')).rejects.toThrow(/links/)
  })

  it('refuses pb_data through a link while the instance is on', async () => {
    symlinkSync('../pb_data', join(pub, 'd'))
    await expect(readAll('/mine/pb_public/d/data.db')).rejects.toThrow(/powered off/)
    await expect(mkVfs().list('/mine/pb_public/d')).rejects.toThrow(/powered off/)
    await expect(writeAll('/mine/pb_public/d/new.txt', 'new')).rejects.toThrow(/powered off/)
    await expect(mkVfs().mkdir('/mine/pb_public/d/a/b')).rejects.toThrow(/powered off/)
    await expect(mkVfs().rename('/mine/pb_public/own.txt', '/mine/pb_public/d/own.txt')).rejects.toThrow(/powered off/)
    expect(readdirSync(join(home, 'pb_data'))).toEqual(['data.db'])
    mine.power = false
    expect(await readAll('/mine/pb_public/d/data.db')).toBe('my data')
  })

  it('an exclusive open does not write through a link', async () => {
    symlinkSync('none.txt', join(pub, 'ahead'))
    await expect(openRead('/mine/pb_public/ahead', 'wx')).rejects.toThrow(/EEXIST/)
    expect(existsSync(join(pub, 'none.txt'))).toBe(false)
  })

  it('refuses very deep paths', async () => {
    await expect(mkVfs().mkdir(`/mine/pb_public/${'d/'.repeat(200)}`)).rejects.toThrow(/too many folders/)
  })

  it('opens only regular files', async () => {
    execFileSync('mkfifo', [join(pub, 'pipe')])
    for (const mode of ['r', 'w', 'r+']) {
      await expect(openRead('/mine/pb_public/pipe', mode)).rejects.toThrow(/not a file/i)
    }
    await expect(readAll('/mine/pb_public/pipe')).rejects.toThrow(/not a file/i)
    await expect(readAll('/mine/pb_public/sub')).rejects.toThrow(/Cannot read a directory/)
  })

  it('does not delete, rename or replace the instance folder itself', async () => {
    await expect(mkVfs().delete('/mine')).rejects.toThrow(/not allowed/)
    await expect(mkVfs().rename('/mine', '/mine/pb_public/x')).rejects.toThrow(/not allowed/)
    await expect(mkVfs().rename('/mine/pb_public', '/mine')).rejects.toThrow(/not allowed/)
    await expect(mkVfs().open('/', 'r')).rejects.toThrow(/instance directory/)
  })

  // Linux resolves each folder from the one already open, so a swap can't redirect it. macOS (development only) can't.
  it.runIf(process.platform === 'linux')(
    'holds when a folder is swapped for a link during the call',
    async () => {
      const sub = join(pub, 'sub')
      const aside = join(pub, 'aside')
      writeFileSync(join(sub, 'data.db'), 'mine')
      let on = true
      let swaps = 0
      // Uneven, so swaps land at every step of the calls below
      const pause = async () => {
        for (let i = Math.floor(Math.random() * 12); i >= 0; i--) await new Promise((r) => setImmediate(r))
      }
      const swapper = (async () => {
        while (on) {
          try {
            renameSync(sub, aside)
            symlinkSync('../../other1/pb_data', sub)
            await pause()
            unlinkSync(sub)
            renameSync(aside, sub)
            swaps++
          } catch {
            // A mkdir made `sub` again while it was away: put the original back
            try {
              rmSync(sub, { recursive: true, force: true })
              renameSync(aside, sub)
            } catch {}
          }
          await pause()
        }
      })()
      const seen = new Set<string>()
      const until = Date.now() + 4000
      while (Date.now() < until) {
        await Promise.all(
          Array.from({ length: 8 }, async (_, i) => {
            await openRead('/mine/pb_public/sub/data.db')
              .then((t) => seen.add(t))
              .catch(() => {})
            await writeAll(`/mine/pb_public/sub/w${i}`, 'w').catch(() => {})
            await mkVfs()
              .mkdir(`/mine/pb_public/sub/d${i}`)
              .catch(() => {})
          })
        )
      }
      on = false
      await swapper
      expect(swaps).toBeGreaterThan(100)
      expect([...seen]).toEqual(['mine'])
      expect(readdirSync(join(other, 'pb_data'))).toEqual(['data.db'])
      expect(readFileSync(otherFile, 'utf8')).toBe('other')
    },
    15000
  )

  it('leaves no folders open', async () => {
    const count = () => readdirSync('/dev/fd').length
    symlinkSync('../../other1', join(pub, 'link'))
    await mkVfs().list('/mine/pb_public')
    const before = count()
    for (let i = 0; i < 200; i++) {
      await mkVfs().list('/mine/pb_public/sub')
      await openRead('/mine/pb_public/own.txt')
      await mkVfs()
        .stat('/mine/pb_public/link/pb_data')
        .catch(() => {})
      await mkVfs()
        .stat('/mine/pb_public/none/x')
        .catch(() => {})
    }
    expect(count()).toBeLessThanOrEqual(before + 2)
  })
})
