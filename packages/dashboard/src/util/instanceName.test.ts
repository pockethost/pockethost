import { beforeEach, describe, expect, it, vi } from 'vitest'

const taken = new Set<string>()
vi.mock('$src/pocketbase-client', () => ({
  client: () => ({
    client: {
      send: async (path: string) => {
        const name = decodeURIComponent(path.split('name=')[1] ?? '')
        if (name.length > 40 || !/^[a-z][a-z0-9-]{2,39}$/.test(name)) throw new Error('invalid')
        if (taken.has(name)) throw new Error('exists')
        return {}
      },
    },
    parseError: (e: Error) => [e.message],
  }),
}))

const { suffixedName, freeSuffixedName, freeCopyName, MAX_NAME_LENGTH } = await import('./instanceName')

const long = 'bpas-applications-hub-google-sheets-wint' // 40 characters

describe('suffixedName', () => {
  it('leaves a short name alone', () => {
    expect(suffixedName('myapp', 'legacy')).toBe('myapp-legacy')
    expect(suffixedName('myapp', 'copy-2')).toBe('myapp-copy-2')
  })

  it('shortens a long name so the suffix fits in 40 characters', () => {
    expect(suffixedName(long, 'legacy')).toBe('bpas-applications-hub-google-shee-legacy')
    expect(suffixedName(long, 'legacy').length).toBe(MAX_NAME_LENGTH)
    expect(suffixedName(long, 'legacy-12').length).toBeLessThanOrEqual(MAX_NAME_LENGTH)
  })

  it('never leaves a hyphen where the name was cut', () => {
    // cutting at 35 characters lands right after "google-"
    expect(suffixedName('bpas-applications-hub-google-sheets', 'copy')).toBe('bpas-applications-hub-google-sheets-copy')
    expect(suffixedName(long, 'copy')).toBe('bpas-applications-hub-google-sheets-copy')
    expect(suffixedName(long, 'copy-2')).toBe('bpas-applications-hub-google-shee-copy-2')
    expect(suffixedName('bpas-applications-hub-google-', 'legacy')).toBe('bpas-applications-hub-google-legacy')
    expect(suffixedName(long, 'legacy-100')).toBe('bpas-applications-hub-google-legacy-100')
  })
})

describe('freeSuffixedName', () => {
  beforeEach(() => taken.clear())

  it('finds a legacy name for a 40-character subdomain', async () => {
    expect(await freeSuffixedName(long, 'legacy')).toBe('bpas-applications-hub-google-shee-legacy')
  })

  it('moves on to -2 when the first is taken, still within 40 characters', async () => {
    taken.add('bpas-applications-hub-google-shee-legacy')
    expect(await freeSuffixedName(long, 'legacy')).toBe('bpas-applications-hub-google-sh-legacy-2')
  })

  it('suggests a copy name for a long subdomain', async () => {
    expect(await freeCopyName(long)).toBe('bpas-applications-hub-google-sheets-copy')
  })
})
