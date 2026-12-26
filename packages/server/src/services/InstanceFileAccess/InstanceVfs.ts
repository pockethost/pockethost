import { InstanceFields, Logger, PocketBase, ensureInstanceDirectoryStructure } from '@'
import { Mode, Stats, createReadStream, createWriteStream } from 'fs'
import { FileHandle, lstat } from 'fs/promises'
import { isAbsolute, join, normalize, resolve, sep } from 'path'
import { INSTANCES_ROOT } from '../../constants'
import { fetchOwner } from '../MothershipAdminClientService/instanceOwners'
import { InstanceVfsUserError, assertInstanceContext, isExpectedVfsClientError, isVfsNotFoundError } from './errors'
import * as fsAsync from './fs-async'
import { POWERED_OFF_ONLY } from './guards'
import { instanceOnEdge, movedInstanceMessage } from './localEdge'
import { SafePath, SafePathOptions, followsLinks, modeToFlags, openFile, withSafePath } from './safePath'
import { VfsScope, instanceAllowedByScope } from './scope'
import { fileAccessSuspension } from './suspension'

const UNIX_SEP_REGEX = /\//g
const WIN_SEP_REGEX = /\\/g

export type VfsEntry = {
  name: string
  isDirectory: boolean
  mode: number
  size: number
  mtime: number
}

export type ResolvedPath = {
  clientPath: string
  /** For display only. It may pass through links, so never open it: use withResolved. */
  fsPath: string
  instance?: InstanceFields
  restOfVirtualPath: string[]
}

const toEntry = (name: string, stat: Stats): VfsEntry => ({
  name,
  isDirectory: stat.isDirectory(),
  mode: stat.mode,
  size: stat.size,
  mtime: stat.mtimeMs,
})

const assertPoweredOff = (instance: InstanceFields, instanceRootDir?: string) => {
  if (instanceRootDir && POWERED_OFF_ONLY.includes(instanceRootDir) && instance.power) {
    throw new Error(`Instance must be powered off first`)
  }
}

/** Refuses the instance's own folder. */
const assertBelowInstance = (restOfVirtualPath: string[], action: string) => {
  if (!restOfVirtualPath.some(Boolean)) {
    throw new InstanceVfsUserError(`${action} the instance folder is not allowed.`)
  }
}

const noSuchFile = (path: string) => Object.assign(new Error(`no such file or directory: ${path}`), { code: 'ENOENT' })

export class InstanceVfs {
  private log: Logger
  private _root: string
  client: PocketBase
  cwd: string
  private scope?: VfsScope
  /** When set, only instances on this edge (edges record id) are listed or reachable. */
  private edgeRecordId?: string

  constructor(client: PocketBase, logger: Logger, scope?: VfsScope, options?: { edgeRecordId?: string }) {
    this.client = client
    this.log = logger.create(`InstanceVfs`)
    this.cwd = normalize(`/`.replace(WIN_SEP_REGEX, '/'))
    this._root = resolve(INSTANCES_ROOT() || process.cwd())
    this.scope = scope
    this.edgeRecordId = options?.edgeRecordId
  }

  private onThisEdge(instance: InstanceFields) {
    return !this.edgeRecordId || instanceOnEdge(instance, this.edgeRecordId)
  }

  /** OwnerId: the instance's owner (its instance_owners row; '' when it has none). */
  private assertInstanceAccess(instance: InstanceFields, ownerId: string) {
    if (!this.scope) {
      return
    }

    if (!instanceAllowedByScope(this.scope, instance.id, ownerId)) {
      throw new Error(`${instance.subdomain} not found.`)
    }
  }

  private async listAccessibleInstances(): Promise<InstanceFields[]> {
    if (!this.scope) {
      const all = await this.client.collection(`instances`).getFullList<InstanceFields>()
      return all.filter((instance) => this.onThisEdge(instance))
    }

    // the user's instances: those with an instance_owners row for them
    const instances = await this.client.collection(`instances`).getFullList<InstanceFields>({
      filter: `instance_owners_via_instance.user ?= ${JSON.stringify(this.scope.userId)}`,
    })

    return instances.filter(
      (instance) => this.onThisEdge(instance) && instanceAllowedByScope(this.scope, instance.id, this.scope!.userId)
    )
  }

  get root() {
    return this._root
  }

  currentDirectory() {
    return this.cwd
  }

  async resolvePath(virtualPath = '.') {
    const { dbg } = this.log.create(`resolvePath`)

    const resolvedVirtualPath = virtualPath.replace(WIN_SEP_REGEX, '/')

    const finalVirtualPath = isAbsolute(resolvedVirtualPath)
      ? normalize(resolvedVirtualPath)
      : join('/', this.cwd, resolvedVirtualPath)

    const [, subdomain, ...restOfVirtualPath] = finalVirtualPath.split('/')
    dbg({
      finalVirtualPath,
      subdomain,
      restOfVirtualPath,
    })

    const fsPathParts: string[] = [this._root]

    const instance = await (async () => {
      dbg(`checking validity`, { subdomain })
      if (!subdomain) return
      const filter = this.scope
        ? `subdomain=${JSON.stringify(subdomain)} && instance_owners_via_instance.user ?= ${JSON.stringify(this.scope.userId)}`
        : `subdomain=${JSON.stringify(subdomain)}`
      const instance = await this.client.collection(`instances`).getFirstListItem<InstanceFields>(filter)
      if (!instance?.id) {
        throw new Error(`${subdomain} not found.`)
      }
      const owner = await fetchOwner(this.client, instance.id)
      this.assertInstanceAccess(instance, owner?.user ?? '')
      /** A moved instance runs on another edge: refuse it here, before its folder would be created. */
      if (!this.onThisEdge(instance)) {
        throw new InstanceVfsUserError(movedInstanceMessage(instance.subdomain))
      }
      /** Checked before ensureInstanceDirectoryStructure so archived instances are never recreated. */
      const suspension = fileAccessSuspension(owner?.expand?.user, instance)
      if (suspension) {
        throw new InstanceVfsUserError(suspension)
      }
      assertPoweredOff(instance, restOfVirtualPath[0])
      fsPathParts.push(instance.id)
      ensureInstanceDirectoryStructure(instance.id, this.log)
      dbg({
        fsPathParts,
        instance,
      })
      return instance
    })()

    const fsPath = resolve(
      join(...fsPathParts, ...restOfVirtualPath)
        .replace(UNIX_SEP_REGEX, sep)
        .replace(WIN_SEP_REGEX, sep)
    )

    const clientPath = finalVirtualPath.replace(WIN_SEP_REGEX, '/')

    dbg({
      clientPath,
      fsPath,
      restOfVirtualPath,
      instance,
    })

    return {
      clientPath,
      fsPath,
      instance,
      restOfVirtualPath,
    } satisfies ResolvedPath
  }

  /** Runs `fn` on a resolved path inside the instance's folder. See withSafePath. */
  private withResolved<T>(
    instance: InstanceFields,
    restOfVirtualPath: string[],
    options: Omit<SafePathOptions, 'guard'>,
    fn: (target: SafePath) => Promise<T>
  ) {
    const guard = (parts: string[]) => assertPoweredOff(instance, parts[0])
    return withSafePath(join(this._root, instance.id), restOfVirtualPath, { ...options, guard }, fn)
  }

  private async readDirEntries(instance: InstanceFields, folder: SafePath): Promise<VfsEntry[]> {
    const fileNames = await fsAsync.readdir(folder.path)
    const stats = await Promise.all(fileNames.map((name) => lstat(join(folder.path, name)).catch(() => undefined)))

    const entries: VfsEntry[] = []
    for (const [i, name] of fileNames.entries()) {
      let stat = stats[i]
      if (stat?.isSymbolicLink()) {
        // Links that are broken or lead outside are left out. One at a time: each walk holds folders open.
        stat = await withSafePath(
          join(this._root, instance.id),
          [...folder.parts, name],
          { follow: true },
          async (target) => target.stat
        ).catch(() => undefined)
      }
      if (stat) entries.push(toEntry(name, stat))
    }
    return entries
  }

  async chdir(path = '.') {
    const { clientPath, instance, restOfVirtualPath } = await this.resolvePath(path)

    if (instance) {
      const stat = await this.withResolved(
        instance,
        restOfVirtualPath,
        { follow: true },
        async (target) => target.stat
      ).catch(() => undefined)
      if (!stat?.isDirectory()) throw noSuchFile(path)
    }

    this.cwd = clientPath
    return this.currentDirectory()
  }

  async list(path = '.'): Promise<VfsEntry[]> {
    const { instance, restOfVirtualPath } = await this.resolvePath(path)

    if (!instance) {
      const instances = await this.listAccessibleInstances()
      return instances.map((i) => ({
        isDirectory: true,
        mode: 0o755,
        size: 0,
        mtime: Date.parse(i.updated),
        name: i.subdomain,
      }))
    }

    // The trailing `.` makes the walk open the folder itself, so it can't be swapped before it is read
    return this.withResolved(instance, [...restOfVirtualPath, '.'], { follow: true }, (folder) =>
      this.readDirEntries(instance, folder)
    )
  }

  async stat(fileName: string): Promise<VfsEntry> {
    const { instance, restOfVirtualPath } = await this.resolvePath(fileName)

    if (!instance) {
      return {
        isDirectory: true,
        mode: 0o755,
        size: 0,
        mtime: Date.now(),
        name: '/',
      }
    }

    const stat = await this.withResolved(instance, restOfVirtualPath, { follow: true }, async (target) => target.stat)
    if (!stat) throw noSuchFile(fileName)
    return toEntry(fileName.split('/').filter(Boolean).pop() || fileName, stat)
  }

  /** Opens a regular file with an fs mode string (`r`, `w`, `a+`, ...). The caller closes the handle. */
  async open(path: string, mode: string): Promise<FileHandle> {
    const { instance, restOfVirtualPath } = await this.resolvePath(path)
    assertInstanceContext(instance)

    const flags = modeToFlags(mode)
    return this.withResolved(instance, restOfVirtualPath, { follow: followsLinks(flags) }, (target) =>
      openFile(target, flags)
    )
  }

  async write(fileName: string, options?: { append?: boolean; start?: number }) {
    const logger = this.log.create(`write`).breadcrumb(this.cwd).breadcrumb(fileName)
    const { dbg, error } = logger
    dbg(`write`)

    const { fsPath, clientPath, instance, restOfVirtualPath } = await this.resolvePath(fileName)
    assertInstanceContext(instance)

    const { append, start } = options || {}

    const flags = modeToFlags(!append ? 'w+' : 'a+')
    const fd = await this.withResolved(instance, restOfVirtualPath, { follow: true }, (target) =>
      openFile(target, flags)
    )
    const stream = createWriteStream(fsPath, { fd, start })

    stream.once('error', (e) => {
      if (isExpectedVfsClientError(e)) {
        dbg(`write(${fileName}) client error`, e)
      } else {
        error(`write(${fileName}) error`)
        error(e)
      }
      this.withResolved(instance, restOfVirtualPath, { follow: true }, ({ path }) => fsAsync.unlink(path)).catch(
        () => {}
      )
    })
    stream.once('close', () => {
      const virtualPath = join(this.cwd, fileName)
      dbg(`write(${virtualPath}) closing`)
      stream.end()
    })
    return {
      stream,
      clientPath,
      fsPath,
      instance,
    }
  }

  async read(fileName: string, options?: { start?: number }) {
    const { dbg } = this.log.create(`read`).breadcrumb(this.cwd).breadcrumb(fileName)
    dbg(`read`)

    const { fsPath, clientPath, instance, restOfVirtualPath } = await this.resolvePath(fileName)
    const { start } = options || {}

    if (!instance) throw new Error('Cannot read a directory')
    const fd = await this.withResolved(instance, restOfVirtualPath, { follow: true }, async (target) => {
      if (target.stat?.isDirectory()) throw new Error('Cannot read a directory')
      return openFile(target, modeToFlags('r'))
    })

    const stream = createReadStream(fsPath, { fd, start })
    return {
      stream,
      clientPath,
      fsPath,
    }
  }

  async delete(path: string) {
    const { dbg } = this.log.create(`delete`).breadcrumb(this.cwd).breadcrumb(path)
    dbg(`delete`)

    const { instance, restOfVirtualPath } = await this.resolvePath(path)
    assertInstanceContext(instance)
    assertBelowInstance(restOfVirtualPath, 'Deleting')

    try {
      await this.withResolved(instance, restOfVirtualPath, { follow: false }, (target) =>
        target.stat?.isDirectory() ? fsAsync.rmdir(target.path) : fsAsync.unlink(target.path)
      )
    } catch (err) {
      if (isVfsNotFoundError(err)) {
        throw new Error(`no such file or directory: ${path}`)
      }
      throw err
    }
  }

  async mkdir(path: string) {
    const { dbg } = this.log.create(`mkdir`).breadcrumb(this.cwd).breadcrumb(path)
    dbg(`mkdir`)

    const { fsPath, instance, restOfVirtualPath } = await this.resolvePath(path)
    assertInstanceContext(instance)

    return this.withResolved(instance, restOfVirtualPath, { follow: true, mkdir: true }, async ({ stat }) => {
      if (!stat?.isDirectory()) {
        throw Object.assign(new Error(`EEXIST: file already exists: ${path}`), { code: 'EEXIST' })
      }
      return fsPath
    })
  }

  /** Acts on links themselves, not on what they point to. */
  async rename(from: string, to: string) {
    const { dbg } = this.log.create(`rename`).breadcrumb(this.cwd).breadcrumb(from).breadcrumb(to)
    dbg(`rename`)

    const source = await this.resolvePath(from)
    const dest = await this.resolvePath(to)
    const { instance: fromInstance } = source
    const { instance: toInstance } = dest

    assertInstanceContext(fromInstance)
    assertInstanceContext(toInstance)
    assertBelowInstance(source.restOfVirtualPath, 'Renaming')
    assertBelowInstance(dest.restOfVirtualPath, 'Replacing')

    return this.withResolved(fromInstance, source.restOfVirtualPath, { follow: false }, (fromTarget) =>
      this.withResolved(toInstance, dest.restOfVirtualPath, { follow: false }, (toTarget) =>
        fsAsync.rename(fromTarget.path, toTarget.path)
      )
    )
  }

  async chmod(_path: string, _mode: Mode) {
    return
  }
}
