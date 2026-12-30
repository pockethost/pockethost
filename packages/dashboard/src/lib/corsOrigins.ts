import type { InstanceSecretCollection } from '@pockethost/server/common'

/**
 * The websites an instance's PH_CORS_ORIGINS secret lets call it from a browser, as the edge reads the list
 * (splitOrigins in packages/pockethost-go/fleet/mapping.go). Empty when every website may: no list, or one with "*".
 */
export const corsOrigins = (secrets: InstanceSecretCollection | null | undefined): string[] => {
  const list = String(secrets?.PH_CORS_ORIGINS ?? '')
    .split(',')
    .map((o) => o.trim())
    .filter(Boolean)
  return list.includes('*') ? [] : [...new Set(list)]
}
