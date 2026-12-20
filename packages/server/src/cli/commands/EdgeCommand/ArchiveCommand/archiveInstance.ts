import {
  ARCHIVE_DEFAULTS,
  DISCORD_ALERT_CHANNEL_URL,
  INSTANCES_ROOT,
  InstanceFields,
  MS_PER_DAY,
  PH_ARCHIVE_LINK_ORIGIN,
  PH_ARCHIVE_LINK_SECRET,
  PH_ARCHIVE_REMOTE,
  deleteInstanceArchive,
  fmtDate,
  isArchivedSuspension,
  listRunningInstanceContainers,
  logger,
  mkArchiveDownloadUrl,
  mkArchivedSuspension,
  mkInstanceDataPath,
  pushSuspension,
  uploadInstanceArchive,
  verifyInstanceArchive,
} from '@'
import { existsSync, rmSync } from 'fs'
import { resolve } from 'path'
import { fetchOwner } from '../../../../services/MothershipAdminClientService/instanceOwners'
import { connectMothership as connect, dirSizeBytes, formatBytes } from '../edgeUtils'

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))

/** Time for the suspension to reach the edge daemon through the mothership mirror. */
const SUSPENSION_SETTLE_MS = 5000

export type ArchiveInstanceOptions = {
  apply?: boolean
  /** Days the download link works; the suspension asks the owner to contact support before then. */
  retentionDays?: number
  /** How long to wait for the edge daemon to stop the instance after suspending it. */
  stopTimeoutMs?: number
}

/**
 * Archive one instance by hand, on any plan (e.g. a fair-use case): suspend, wait for it to stop, upload, verify,
 * delete local data. Nothing archives instances automatically. No email is sent; the signed download link is printed so
 * it can go in a personal reply. Nothing deletes the archive on its own; `edge archive restore <id>` brings it back.
 */
export const archiveInstance = async (
  instanceId: string,
  { apply = false, retentionDays = ARCHIVE_DEFAULTS.retentionDays, stopTimeoutMs = 60_000 }: ArchiveInstanceOptions = {}
) => {
  const { info, error } = logger().create(`archiveInstance`)
  const mode = apply ? `APPLY` : `DRY RUN`
  const remote = PH_ARCHIVE_REMOTE()
  const linkSecret = PH_ARCHIVE_LINK_SECRET()
  if (!linkSecret) throw new Error(`PH_ARCHIVE_LINK_SECRET (or PH_SECRET) must be set to sign download links`)

  const pb = await connect()
  const instance = await pb.collection(`instances`).getOne<InstanceFields>(instanceId)
  if (isArchivedSuspension(instance.suspension))
    throw new Error(`${instance.subdomain} (${instanceId}) is already archived`)
  const dir = mkInstanceDataPath(instanceId)
  if (!existsSync(dir)) throw new Error(`${dir} does not exist; nothing to archive`)

  const bytes = await dirSizeBytes(dir)
  const ownerRow = await fetchOwner(pb, instanceId)
  const owner = ownerRow?.expand?.user
  const label = `${instance.subdomain} (${instanceId}, ${formatBytes(bytes)}, owner ${owner?.email ?? ownerRow?.user ?? `none`}, plan ${owner?.subscription ?? `?`})`
  const restoreBy = new Date(Date.now() + retentionDays * MS_PER_DAY)
  info(`[${mode}] ${label} -> ${remote}, download link until ${fmtDate(restoreBy)}`)
  if (!apply) return

  const revert = () =>
    pb
      .collection(`instances`)
      .update(instanceId, { suspension: instance.suspension })
      .catch((e) => error(`could not reset suspension for ${instanceId}`, e))

  // An existing suspension (e.g. fair use) is kept underneath the archive reason and comes back on restore.
  await pb.collection(`instances`).update(instanceId, {
    suspension: pushSuspension(mkArchivedSuspension(restoreBy), instance.suspension),
  })
  info(`Suspended; waiting for it to stop`)

  // A suspended instance is stopped by the edge daemon once the change reaches it through the mothership mirror.
  const deadline = Date.now() + stopTimeoutMs
  await sleep(SUSPENSION_SETTLE_MS)
  while ((await listRunningInstanceContainers()).some((c) => c.instanceId === instanceId)) {
    if (Date.now() > deadline) {
      await revert()
      throw new Error(`${instanceId} is still running after ${stopTimeoutMs}ms; suspension reverted`)
    }
    await sleep(2000)
  }

  try {
    const digest = await uploadInstanceArchive(resolve(INSTANCES_ROOT()), instanceId, remote)
    await verifyInstanceArchive(remote, instanceId, digest)
    rmSync(dir, { recursive: true, force: true })
    const link = mkArchiveDownloadUrl(
      PH_ARCHIVE_LINK_ORIGIN(),
      instanceId,
      Math.floor(restoreBy.getTime() / 1000),
      linkSecret
    )
    const line = `[archive-instance] archived ${label} -> ${formatBytes(digest.bytes)} compressed`
    info(line)
    info(`Download link (works until ${fmtDate(restoreBy)}):\n${link}`)
    info(`Restore with: pnpm prod:cli edge archive restore ${instanceId}`)
    await postDiscord(line)
  } catch (e) {
    await revert()
    await deleteInstanceArchive(remote, instanceId).catch(() => {})
    throw e
  }
}

const postDiscord = async (content: string) => {
  const url = DISCORD_ALERT_CHANNEL_URL()
  if (!url) return
  await fetch(url, {
    method: `POST`,
    headers: { 'Content-Type': `application/json` },
    body: JSON.stringify({ content }),
  }).catch(() => {})
}
