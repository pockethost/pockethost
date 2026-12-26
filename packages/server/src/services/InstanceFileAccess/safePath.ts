import { Stats, constants } from 'fs'
import { FileHandle, lstat, mkdir, open, readlink } from 'fs/promises'
import { InstanceVfsUserError } from './errors'

const { O_APPEND, O_CREAT, O_DIRECTORY, O_EXCL, O_NOFOLLOW, O_NONBLOCK, O_RDONLY, O_RDWR, O_TRUNC, O_WRONLY } =
  constants

const MAX_LINKS = 40
const MAX_OPEN_FOLDERS = 128

export type SafePath = {
  /** Usable only inside the withSafePath callback. */
  path: string
  /** Lstat of `path`; undefined when nothing is there. */
  stat?: Stats
  /** Where `path` really is, relative to the root, with links resolved. */
  parts: string[]
}

export type SafePathOptions = {
  /** Resolve the last component too when it is a link. */
  follow: boolean
  /** Create missing folders, the last component included. */
  mkdir?: boolean
  /** Throws to refuse a real location. Runs before anything is created there and before the callback. */
  guard?: (parts: string[]) => void
}

type Folder = { fh: FileHandle; path: string }

const fsError = (code: string, message: string) => Object.assign(new Error(`${code}: ${message}`), { code })

const hasCode = (err: unknown, ...codes: string[]) => codes.includes((err as NodeJS.ErrnoException)?.code ?? '')

const outside = () => new InstanceVfsUserError(`This path leads outside the instance.`)

const notAFile = () => new InstanceVfsUserError(`This path is not a file.`)

/**
 * On Linux, children are addressed through the open folder, so replacing the folder with a link can't redirect them.
 * Elsewhere (development only) plain paths are used, which is not safe against concurrent changes.
 */
const openFolder = async (path: string, flags = 0): Promise<Folder> => {
  const fh = await open(path, O_RDONLY | O_DIRECTORY | flags)
  return { fh, path: process.platform === 'linux' ? `/proc/self/fd/${fh.fd}` : path }
}

const lstatIfExists = (path: string) =>
  lstat(path).catch((err) => {
    if (hasCode(err, 'ENOENT')) return undefined
    throw err
  })

/** Walks `parts` from the first of `folders`, pushing every folder it opens there. The caller closes them. */
const walk = async (folders: Folder[], parts: string[], options: SafePathOptions): Promise<SafePath> => {
  const { follow, guard } = options
  const pending = parts.filter(Boolean)
  const real: string[] = []
  const current = () => folders[folders.length - 1]!
  let links = 0

  while (pending.length) {
    const name = pending.shift()!
    if (!name || name === '.') continue
    if (name === '..') {
      if (folders.length === 1) throw outside()
      await folders.pop()!.fh.close()
      real.pop()
      continue
    }

    const path = `${current().path}/${name}`
    const isLast = !pending.length
    let stat = await lstatIfExists(path)

    if (!stat && options.mkdir) {
      guard?.([...real, name])
      await mkdir(path).catch((err) => {
        if (!hasCode(err, 'EEXIST')) throw err
      })
      stat = await lstatIfExists(path)
    }

    if (stat?.isSymbolicLink() && (follow || !isLast)) {
      if (++links > MAX_LINKS) throw new InstanceVfsUserError(`This path has too many links.`)
      const target = await readlink(path)
      if (target.startsWith('/')) throw outside()
      pending.unshift(...target.split('/'))
      continue
    }

    if (isLast) {
      real.push(name)
      guard?.(real)
      return { path, stat, parts: real }
    }

    if (!stat) throw fsError('ENOENT', 'no such file or directory')
    if (!stat.isDirectory()) throw fsError('ENOTDIR', 'not a directory')
    if (folders.length >= MAX_OPEN_FOLDERS) throw new InstanceVfsUserError(`This path has too many folders.`)
    folders.push(await openFolder(path, O_NOFOLLOW))
    real.push(name)
  }

  // The path ended on an open folder: the root, or a trailing `.`, `..` or `/`.
  guard?.(real)
  return { path: current().path, stat: await current().fh.stat(), parts: real }
}

/**
 * Resolves `parts` one component at a time below `root` (trusted, chosen by the host) and runs `fn` on the result.
 * Links are followed only while they stay below `root`.
 */
export const withSafePath = async <T>(
  root: string,
  parts: string[],
  options: SafePathOptions,
  fn: (target: SafePath) => Promise<T>
): Promise<T> => {
  const folders = [await openFolder(root)]
  try {
    return await fn(await walk(folders, parts, options))
  } catch (err) {
    // O_NOFOLLOW met a link that was not there a moment ago
    if (hasCode(err, 'ELOOP')) throw new InstanceVfsUserError(`This path changed while it was in use. Try again.`)
    throw err
  } finally {
    await Promise.allSettled(folders.map(({ fh }) => fh.close()))
  }
}

const WRITE = O_WRONLY | O_CREAT
const READ_WRITE = O_RDWR | O_CREAT

/** Every mode ssh2's flagsToString returns, as open(2) flags. */
const FLAGS_BY_MODE: Record<string, number> = {
  r: O_RDONLY,
  'r+': O_RDWR,
  w: WRITE | O_TRUNC,
  wx: WRITE | O_TRUNC | O_EXCL,
  xw: WRITE | O_TRUNC | O_EXCL,
  'w+': READ_WRITE | O_TRUNC,
  'wx+': READ_WRITE | O_TRUNC | O_EXCL,
  'xw+': READ_WRITE | O_TRUNC | O_EXCL,
  a: WRITE | O_APPEND,
  ax: WRITE | O_APPEND | O_EXCL,
  xa: WRITE | O_APPEND | O_EXCL,
  'a+': READ_WRITE | O_APPEND,
  'ax+': READ_WRITE | O_APPEND | O_EXCL,
  'xa+': READ_WRITE | O_APPEND | O_EXCL,
}

export const modeToFlags = (mode: string) => {
  const flags = FLAGS_BY_MODE[mode]
  if (flags === undefined) throw new InstanceVfsUserError(`Cannot open a file with mode ${mode}.`)
  return flags
}

/** An exclusive open never follows a link at the end of the path: the link itself already exists. */
export const followsLinks = (flags: number) => !(flags & O_EXCL)

/** Opens regular files only. Checked before opening, since opening a pipe or device can have effects, and again after. */
export const openFile = async ({ path, stat }: SafePath, flags: number): Promise<FileHandle> => {
  if (stat && !stat.isFile() && followsLinks(flags)) throw notAFile()
  const fh = await open(path, flags | O_NOFOLLOW | O_NONBLOCK).catch((err) => {
    throw hasCode(err, 'ENXIO', 'ENODEV', 'EISDIR') ? notAFile() : err
  })
  try {
    if (!(await fh.stat()).isFile()) throw notAFile()
    return fh
  } catch (err) {
    await fh.close()
    throw err
  }
}
