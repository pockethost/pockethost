import type { InstanceSecretCollection } from '@pockethost/server/common'
import { describe, expect, it } from 'vitest'
import { corsOrigins } from './corsOrigins'

describe('corsOrigins', () => {
  it('reads the list as the edge does', () => {
    expect(corsOrigins({ PH_CORS_ORIGINS: 'https://a.com, https://*.b.com,,https://a.com ' })).toEqual([
      'https://a.com',
      'https://*.b.com',
    ])
  })

  it('is empty when every website may call the instance', () => {
    const open: (InstanceSecretCollection | null | undefined)[] = [
      null,
      undefined,
      {},
      { OTHER: 'x' },
      { PH_CORS_ORIGINS: ' , ' },
      { PH_CORS_ORIGINS: 'https://a.com, *' },
    ]
    for (const s of open) expect(corsOrigins(s)).toEqual([])
  })
})
