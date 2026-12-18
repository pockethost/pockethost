import { isLegacyPocketBaseVersion } from './legacySunset'

/**
 * Moving off sfo-2 (the Docker server): its instances move by Duplicate into another region (the copy gets the latest
 * PocketBase); the owner tests the copy, then renames the two. The original is never changed.
 */

/** The fields the callout needs from an instance record. */
export type RegionMoveInstance = {
  id: string
  subdomain: string
  version: string
  duplicateOf?: string
  duplicateStatus?: string
}

const asList = <T>(instances: T[] | Record<string, T>): T[] =>
  Array.isArray(instances) ? instances : Object.values(instances)

/**
 * The copy that took over this original: a finished copy of it whose name the original's now extends. Completing the
 * migration renames the original <name>-legacy and gives the copy <name>; someone who renames the two by hand usually
 * picks a suffix too (<name>-old). Undefined while the original hasn't been migrated.
 */
export const migratedTo = <T extends RegionMoveInstance>(
  instances: T[] | Record<string, T>,
  original: RegionMoveInstance
): T | undefined =>
  asList(instances).find(
    (c) =>
      c.duplicateOf === original.id && c.duplicateStatus === 'ready' && original.subdomain.startsWith(`${c.subdomain}-`)
  )

/**
 * Instances still on sfo-2, sorted by name; `onDocker` says which (undefined = not known yet). Unfinished copies are
 * left out (none are made on sfo-2 any more), and so are originals already migrated (their copy took over).
 */
export const instancesToMove = <T extends RegionMoveInstance>(
  instances: T[] | Record<string, T>,
  onDocker: (i: T) => boolean | undefined
): T[] =>
  asList(instances)
    .filter(
      (i) =>
        onDocker(i) === true &&
        i.duplicateStatus !== 'copying' &&
        i.duplicateStatus !== 'failed' &&
        !migratedTo(instances, i)
    )
    .sort((a, b) => a.subdomain.localeCompare(b.subdomain))

/** Whether any of these runs PocketBase 0.22 or older (retiring on its own date). */
export const anyLegacy = (instances: RegionMoveInstance[]) =>
  instances.some((i) => isLegacyPocketBaseVersion(i.version))
