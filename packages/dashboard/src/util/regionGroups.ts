/** Where an edge is, as customers see it. `country` is ISO 3166-1 alpha-2 (for a flag); may be ''. */
export type Region = { id: string; name: string; country: string }

/** The region a new instance goes to unless the customer picks another. Matches the mothership's default. */
export const DEFAULT_REGION = 'sfo'

export const CONTINENTS = ['North America', 'South America', 'Europe', 'Africa', 'Asia', 'Oceania', 'Other'] as const
export type Continent = (typeof CONTINENTS)[number]

const byContinent: Record<Exclude<Continent, 'Other'>, string> = {
  'North America': 'US CA MX PR CR PA GT',
  'South America': 'BR CL AR CO PE UY EC',
  Europe: 'GB IE NL DE FR ES PT IT SE NO FI DK PL CH AT BE CZ RO GR UA LU',
  Africa: 'ZA NG KE EG MA GH',
  Asia: 'IN SG JP KR HK TW CN ID MY TH VN PH IL AE SA QA TR BH',
  Oceania: 'AU NZ',
}
const continentOfCountry: Record<string, Continent> = Object.fromEntries(
  Object.entries(byContinent).flatMap(([continent, codes]) => codes.split(' ').map((c) => [c, continent as Continent]))
)

export const continentOf = (country: string): Continent => continentOfCountry[country.toUpperCase()] ?? 'Other'

/** ISO 3166-1 alpha-2 code -> flag emoji (two regional indicator symbols), or a globe when unknown. */
export const flagOf = (country: string) =>
  /^[A-Z]{2}$/.test(country) ? String.fromCodePoint(...[...country].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65)) : '🌐'

export const regionLabel = (r: Region) => r.name || r.id

/** Regions grouped by continent (in CONTINENTS order, empty groups dropped), each group sorted by label. */
export const groupRegions = (regions: Region[]): { continent: Continent; regions: Region[] }[] =>
  CONTINENTS.map((continent) => ({
    continent,
    regions: regions
      .filter((r) => continentOf(r.country) === continent)
      .sort((a, b) => regionLabel(a).localeCompare(regionLabel(b))),
  })).filter((g) => g.regions.length > 0)

/** One entry per region id, from edge -> region rows (a region may have several edges). */
export const distinctRegions = (rows: Region[]): Region[] => [...new Map(rows.map((r) => [r.id, r])).values()]

/** The region to preselect: the default when it's offered, else the first offered, else the default. */
export const initialRegion = (regions: Region[]) =>
  regions.some((r) => r.id === DEFAULT_REGION) ? DEFAULT_REGION : (regions[0]?.id ?? DEFAULT_REGION)
