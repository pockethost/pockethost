import { describe, expect, it } from 'vitest'
import { continentOf, distinctRegions, flagOf, groupRegions, initialRegion, type Region } from './regionGroups'

const r = (id: string, name: string, country: string): Region => ({ id, name, country })

describe('region grouping', () => {
  it('groups by continent in a fixed order and sorts each group by name', () => {
    const groups = groupRegions([
      r('syd', 'Sydney', 'AU'),
      r('sfo', 'San Francisco', 'US'),
      r('atl', 'Atlanta', 'US'),
      r('fra', 'Frankfurt', 'DE'),
    ])
    expect(groups.map((g) => g.continent)).toEqual(['North America', 'Europe', 'Oceania'])
    expect(groups[0]!.regions.map((x) => x.id)).toEqual(['atl', 'sfo'])
  })

  it('puts unknown or missing countries under Other', () => {
    expect(continentOf('')).toBe('Other')
    expect(groupRegions([r('zzz', '', '')])[0]!.continent).toBe('Other')
  })

  it('dedupes regions that have several edges', () => {
    expect(distinctRegions([r('sfo', 'San Francisco', 'US'), r('sfo', 'San Francisco', 'US')])).toHaveLength(1)
  })

  it('preselects sfo when offered, else the first region', () => {
    expect(initialRegion([r('ams', 'Amsterdam', 'NL'), r('sfo', 'San Francisco', 'US')])).toBe('sfo')
    expect(initialRegion([r('ams', 'Amsterdam', 'NL')])).toBe('ams')
    expect(initialRegion([])).toBe('sfo')
  })

  it('renders flags from country codes', () => {
    expect(flagOf('US')).toBe('🇺🇸')
    expect(flagOf('')).toBe('🌐')
  })
})

describe('public regions', () => {
  it('has a map position for every public region', async () => {
    const { PUBLIC_REGIONS, REGION_COORDS } = await import('./regionGroups')
    expect(PUBLIC_REGIONS.filter((r) => !REGION_COORDS[r.id])).toEqual([])
  })
})
