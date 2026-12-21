import { mkdtempSync } from 'fs'
import { tmpdir } from 'os'
import { join } from 'path'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const root = mkdtempSync(join(tmpdir(), 'vfs-edge-'))
const ensureDirs = vi.fn()

vi.mock('@', () => ({ ensureInstanceDirectoryStructure: (...args: unknown[]) => ensureDirs(...args) }))
vi.mock('../../constants', () => ({ INSTANCES_ROOT: () => root }))

const { InstanceVfs } = await import('./InstanceVfs')
const { InstanceVfsUserError } = await import('./errors')

const SFO = 'sfoEdge'
const user = 'user1'
const instances = [
  { id: 'local1', subdomain: 'kept', edge: SFO, power: false, suspension: '', updated: '2026-12-20' },
  { id: 'legacy1', subdomain: 'nolabel', edge: '', power: false, suspension: '', updated: '2026-12-20' },
  { id: 'moved1', subdomain: 'cluster', edge: 'sjcEdge', power: true, suspension: '', updated: '2026-12-20' },
]

const client = {
  collection: (name: string) => ({
    getFullList: async () => (name === 'instances' ? instances : []),
    getFirstListItem: async (filter: string) => {
      if (name === 'instance_owners') return { user, expand: { user: { suspension: '' } } }
      const found = instances.find((i) => filter.includes(`subdomain="${i.subdomain}"`))
      if (!found) throw new Error('not found')
      return found
    },
  }),
}

const log: any = { create: () => log, breadcrumb: () => log, dbg: () => {}, error: () => {} }

const mkVfs = () => new InstanceVfs(client as any, log, { userId: user, instanceIds: null }, { edgeRecordId: SFO })

describe('InstanceVfs on an edge', () => {
  beforeEach(() => ensureDirs.mockClear())

  it('lists only instances on this edge or with no edge', async () => {
    const names = (await mkVfs().list('/')).map((e) => e.name)
    expect(names).toEqual(['kept', 'nolabel'])
  })

  it('refuses writes, deletes and listings in a moved instance without making its folder', async () => {
    const vfs = mkVfs()
    for (const op of [
      () => vfs.write('/cluster/pb_public/index.html'),
      () => vfs.delete('/cluster/pb_public/index.html'),
      () => vfs.mkdir('/cluster/pb_public/new'),
      () => vfs.list('/cluster/pb_public'),
      () => vfs.resolvePath('/cluster'),
    ]) {
      await expect(op()).rejects.toThrow(InstanceVfsUserError)
      await expect(op()).rejects.toThrow(/cluster is in another region.*pockethost deploy/)
    }
    expect(ensureDirs).not.toHaveBeenCalled()
  })

  it('still serves instances on this edge', async () => {
    const vfs = mkVfs()
    const { fsPath, instance } = await vfs.resolvePath('/kept/pb_public')
    expect(instance?.id).toBe('local1')
    expect(fsPath).toBe(join(root, 'local1', 'pb_public'))
    expect(ensureDirs).toHaveBeenCalledWith('local1', expect.anything())
  })

  it('lists every instance when no edge is set (FTP path unchanged)', async () => {
    const vfs = new InstanceVfs(client as any, log, { userId: user, instanceIds: null })
    expect((await vfs.list('/')).map((e) => e.name)).toEqual(['kept', 'nolabel', 'cluster'])
  })
})
