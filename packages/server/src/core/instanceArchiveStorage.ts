import { ChildProcess, execFile, spawn } from 'child_process'
import { promisify } from 'util'
import { archiveObjectName } from './instanceArchive'

/**
 * Reading the inactivity archives through rclone (production: IDrive e2). Archives are `tar | zstd` of
 * `$DATA_ROOT/instances/<id>/`, stored at `<remote>/<id>.tar.zst`. Nothing writes new ones.
 */

const execFileAsync = promisify(execFile)

const remotePath = (remote: string, instanceId: string) =>
  `${remote.replace(/\/+$/, '')}/${archiveObjectName(instanceId)}`

const waitExit = (proc: ChildProcess, label: string) =>
  new Promise<void>((resolve, reject) => {
    let stderr = ``
    proc.stderr?.on(`data`, (d) => {
      stderr += d.toString()
      if (stderr.length > 4000) stderr = stderr.slice(-4000)
    })
    proc.once(`error`, reject)
    proc.once(`close`, (code) => {
      if (code === 0) resolve()
      else reject(new Error(`${label} exited with ${code}: ${stderr.trim()}`))
    })
  })

/** Rclone cat | zstd -d | tar -x into `intoDir`, which ends up holding `<id>/`. */
export const downloadInstanceArchive = async (remote: string, instanceId: string, intoDir: string) => {
  const cat = spawn(`rclone`, [`cat`, remotePath(remote, instanceId)], { stdio: [`ignore`, `pipe`, `pipe`] })
  const unzstd = spawn(`zstd`, [`-d`, `-q`, `-c`], { stdio: [`pipe`, `pipe`, `pipe`] })
  const untar = spawn(`tar`, [`-C`, intoDir, `-xf`, `-`], { stdio: [`pipe`, `ignore`, `pipe`] })
  cat.stdout!.pipe(unzstd.stdin!)
  unzstd.stdout!.pipe(untar.stdin!)
  await Promise.all([waitExit(cat, `rclone cat`), waitExit(unzstd, `zstd -d`), waitExit(untar, `tar -x`)])
}

export type ArchiveListing = { name: string; size: number; modTimeMs: number }

export const listInstanceArchives = async (remote: string): Promise<ArchiveListing[]> => {
  try {
    const { stdout } = await execFileAsync(`rclone`, [`lsjson`, `--files-only`, remote], {
      maxBuffer: 256 * 1024 * 1024,
    })
    const rows = JSON.parse(stdout) as Array<{ Name: string; Size: number; ModTime: string }>
    return rows.map((r) => ({ name: r.Name, size: r.Size, modTimeMs: Date.parse(r.ModTime) }))
  } catch (e) {
    // A prefix with no objects yet does not exist on S3 remotes.
    if (`${e}`.includes(`directory not found`)) return []
    throw e
  }
}

export const deleteInstanceArchive = async (remote: string, instanceId: string) => {
  await execFileAsync(`rclone`, [`deletefile`, remotePath(remote, instanceId)])
}
