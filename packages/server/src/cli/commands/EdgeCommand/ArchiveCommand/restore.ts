import {
  DATA_ROOT,
  InstanceFields,
  PH_ARCHIVE_REMOTE,
  PocketBase,
  dirHasAnyFile,
  downloadInstanceArchive,
  isArchivedSuspension,
  logger,
  mkInstanceDataPath,
  popSuspension,
} from '@'
import { existsSync, mkdirSync, renameSync, rmSync } from 'fs'
import { join, resolve } from 'path'
import { fetchOwner } from '../../../../services/MothershipAdminClientService/instanceOwners'
import { connectMothership as connect, mapLimit } from '../edgeUtils'

/**
 * Inactivity archiving is discontinued (Ben, 2026-12-20) and every archived instance is restored: its folder comes back
 * from the archive, it is powered off, and the archive reason is taken off its suspension (an earlier reason, e.g. fair
 * use, comes back into force).
 *
 * Each archive is unpacked into a staging folder beside the instances folder first and moved into place only when it
 * unpacked whole, so a failed download never leaves a half-restored instance. The local folder is replaced only when it
 * holds no files (the empty pb_data/pb_hooks/... skeleton the edge recreates); one with files is left alone and
 * reported. The archive stays in storage.
 */

export type RestoreOptions = {
  apply?: boolean
  /** Archives downloaded at once. */
  concurrency?: number
}

export type RestoreSummary = { restored: number; skipped: number; failed: number }

const stagingRoot = () => resolve(DATA_ROOT(`instance-restore`))

/** The archived instances: the ids given, in that order, or every archived instance when none are given. */
const archivedInstances = async (pb: PocketBase, ids: string[]) => {
  if (ids.length > 0) {
    const out: InstanceFields[] = []
    for (const id of ids) out.push(await pb.collection(`instances`).getOne<InstanceFields>(id))
    return out
  }
  const all = await pb.collection(`instances`).getFullList<InstanceFields>({
    filter: `suspension ~ "Archived:%"`,
    sort: `id`,
    batch: 1000,
  })
  return all.filter((i) => isArchivedSuspension(i.suspension))
}

export const restoreArchivedInstances = async (
  ids: string[],
  { apply = false, concurrency = 4 }: RestoreOptions = {}
): Promise<RestoreSummary> => {
  const { info, error } = logger().create(`archiveRestore`)
  const mode = apply ? `APPLY` : `DRY RUN`
  const remote = PH_ARCHIVE_REMOTE()
  const staging = stagingRoot()
  const pb = await connect()
  const summary: RestoreSummary = { restored: 0, skipped: 0, failed: 0 }

  const instances = await archivedInstances(pb, ids)
  info(`[${mode}] ${instances.length} instance(s) from ${remote}, ${concurrency} at a time`)
  if (apply) mkdirSync(staging, { recursive: true })

  // SIGINT/SIGTERM lets the restores in flight finish, then stops.
  let stopping = false
  const onSignal = () => {
    if (!stopping) info(`stopping after the restores in flight`)
    stopping = true
  }
  process.on(`SIGINT`, onSignal)
  process.on(`SIGTERM`, onSignal)

  let done = 0
  try {
    await mapLimit(instances, concurrency, async (instance) => {
      if (stopping) return
      const { id, subdomain } = instance
      const label = `${subdomain} (${id})`
      const n = () => `[${++done}/${instances.length}]`
      try {
        if (!isArchivedSuspension(instance.suspension)) {
          summary.skipped++
          info(`${n()} skip, not archived: ${label}`)
          return
        }
        const dir = mkInstanceDataPath(id)
        if (dirHasAnyFile(dir)) {
          summary.skipped++
          error(`${n()} skip, ${dir} already has files: ${label}`)
          return
        }
        if (!apply) {
          summary.restored++
          info(`${n()} would restore: ${label}`)
          return
        }

        const unpacked = join(staging, id)
        rmSync(unpacked, { recursive: true, force: true })
        await downloadInstanceArchive(remote, id, staging)
        if (!existsSync(unpacked)) throw new Error(`the archive has no ${id}/ folder`)
        // Re-check right before the swap: nothing may have written into the folder meanwhile.
        if (dirHasAnyFile(dir)) throw new Error(`${dir} got files during the download; left alone`)
        rmSync(dir, { recursive: true, force: true })
        renameSync(unpacked, dir)

        const previous = popSuspension(instance.suspension)
        await pb.collection(`instances`).update(id, { suspension: previous, power: false })
        summary.restored++
        info(
          `${n()} restored, powered off: ${label}${previous ? `; still suspended: ${JSON.stringify(previous)}` : ``}`
        )

        if (instance.cname?.trim()) {
          // The daily sweep removed its Cloudflare custom hostname while archived; put it back.
          const res = await pb
            .send(`/api/cloudflare/hostnames/register/${id}`, { method: `POST` })
            .catch((e: unknown) => ({ status: `failed`, error: `${e}` }))
          info(`  custom domain ${instance.cname}: ${JSON.stringify(res)}`)
        }
        const owner = (await fetchOwner(pb, id))?.expand?.user
        if (owner?.suspension) info(`  the owner's account is suspended: ${JSON.stringify(owner.suspension)}`)
      } catch (e) {
        summary.failed++
        error(`${n()} FAILED: ${label}`, e)
        rmSync(join(staging, id), { recursive: true, force: true })
      }
    })
  } finally {
    process.off(`SIGINT`, onSignal)
    process.off(`SIGTERM`, onSignal)
  }

  info(
    `[archive-restore ${mode}] ${summary.restored} restored, ${summary.skipped} skipped, ${summary.failed} failed` +
      (stopping ? ` (stopped early)` : ``)
  )
  return summary
}
