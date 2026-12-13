import { isLegacyPocketBaseVersion } from './legacySunset'

/**
 * Moving off sfo-2 (the Docker server): its instances move by Duplicate into another region (the copy gets the latest
 * PocketBase); the owner tests the copy, then renames the two. The original is never changed.
 */

/** The fields the callout needs from an instance record. */
export type RegionMoveInstance = { id: string; subdomain: string; version: string; duplicateStatus?: string }

/**
 * Instances still on sfo-2, sorted by name; `onDocker` says which (undefined = not known yet). Unfinished copies are
 * left out (none are made on sfo-2 any more).
 */
export const instancesToMove = <T extends RegionMoveInstance>(
  instances: T[] | Record<string, T>,
  onDocker: (i: T) => boolean | undefined
): T[] =>
  (Array.isArray(instances) ? instances : Object.values(instances))
    .filter((i) => onDocker(i) === true && i.duplicateStatus !== 'copying' && i.duplicateStatus !== 'failed')
    .sort((a, b) => a.subdomain.localeCompare(b.subdomain))

/** Whether any of these runs PocketBase 0.22 or older (retiring on its own date). */
export const anyLegacy = (instances: RegionMoveInstance[]) =>
  instances.some((i) => isLegacyPocketBaseVersion(i.version))
