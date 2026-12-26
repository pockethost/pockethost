import { Logger } from '@'
import { existsSync, lstatSync, mkdirSync, readdirSync } from 'fs'
import { join } from 'path'
import { mkInstanceDataPath } from '../constants'

/** True when `dir` contains at least one regular file anywhere below it. */
export const dirHasAnyFile = (dir: string): boolean => {
  if (!existsSync(dir)) return false
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.isFile()) return true
    if (entry.isDirectory() && dirHasAnyFile(join(dir, entry.name))) return true
  }
  return false
}

export function ensureInstanceDirectoryStructure(instanceId: string, logger: Logger) {
  const { dbg } = logger
  ;['pb_data', 'pb_migrations', 'pb_public', 'logs', 'pb_hooks'].forEach((dir) => {
    const path = mkInstanceDataPath(instanceId, dir)
    // lstat, not existsSync: a link counts as present wherever it points
    if (!lstatSync(path, { throwIfNoEntry: false })) {
      dbg(`Creating ${path}`)
      mkdirSync(path, { recursive: true })
    }
  })
}
