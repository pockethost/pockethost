/** Where an edge is, as customers see it. `country` is ISO 3166-1 alpha-2 (for a flag); may be ''. */
export type Region = { id: string; name: string; country: string }

/** The region a new instance goes to unless the customer picks another. Matches the mothership's default. */
export const DEFAULT_REGION = 'sjc'

/** Sfo-2's region (the Docker server): it takes no new instances; its instances move by Duplicate into another region. */
export const DOCKER_REGION = 'sfo'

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

/** Where each region's edges are, [lat, lon], for the map. Regions not listed don't get a marker. */
export const REGION_COORDS: Record<string, [number, number]> = {
  sfo: [37.77, -122.42],
  sjc: [37.34, -121.89],
  lax: [34.05, -118.24],
  sea: [47.61, -122.33],
  hnl: [21.31, -157.86],
  dfw: [32.78, -96.8],
  ord: [41.88, -87.63],
  atl: [33.75, -84.39],
  mia: [25.76, -80.19],
  ewr: [40.74, -74.17],
  yto: [43.65, -79.38],
  mex: [19.43, -99.13],
  sao: [-23.55, -46.63],
  scl: [-33.45, -70.67],
  lhr: [51.51, -0.13],
  man: [53.48, -2.24],
  ams: [52.37, 4.9],
  cdg: [48.86, 2.35],
  fra: [50.11, 8.68],
  mad: [40.42, -3.7],
  sto: [59.33, 18.07],
  waw: [52.23, 21.01],
  tlv: [32.08, 34.78],
  jnb: [-26.2, 28.05],
  bom: [19.08, 72.88],
  del: [28.61, 77.21],
  blr: [12.97, 77.59],
  sgp: [1.35, 103.82],
  icn: [37.57, 126.98],
  nrt: [35.68, 139.65],
  itm: [34.69, 135.5],
  syd: [-33.87, 151.21],
  mel: [-37.81, 144.96],
}

/**
 * Every region new instances can go to, for pages that can't read `edge_regions` (it needs a signed-in user), such as
 * the homepage. Matches the mothership's `regions` collection as of Dec 10, 2026; update it when a region opens.
 */
export const PUBLIC_REGIONS: Region[] = [
  ['atl', 'Atlanta', 'US'],
  ['ord', 'Chicago', 'US'],
  ['dfw', 'Dallas', 'US'],
  ['hnl', 'Honolulu', 'US'],
  ['lax', 'Los Angeles', 'US'],
  ['mex', 'Mexico City', 'MX'],
  ['mia', 'Miami', 'US'],
  ['ewr', 'New Jersey', 'US'],
  ['sfo', 'San Francisco', 'US'],
  ['sea', 'Seattle', 'US'],
  ['sjc', 'Silicon Valley', 'US'],
  ['scl', 'Santiago', 'CL'],
  ['sao', 'São Paulo', 'BR'],
  ['ams', 'Amsterdam', 'NL'],
  ['fra', 'Frankfurt', 'DE'],
  ['lhr', 'London', 'GB'],
  ['mad', 'Madrid', 'ES'],
  ['man', 'Manchester', 'GB'],
  ['cdg', 'Paris', 'FR'],
  ['sto', 'Stockholm', 'SE'],
  ['jnb', 'Johannesburg', 'ZA'],
  ['blr', 'Bangalore', 'IN'],
  ['del', 'Delhi NCR', 'IN'],
  ['bom', 'Mumbai', 'IN'],
  ['itm', 'Osaka', 'JP'],
  ['icn', 'Seoul', 'KR'],
  ['sgp', 'Singapore', 'SG'],
  ['nrt', 'Tokyo', 'JP'],
  ['mel', 'Melbourne', 'AU'],
  ['syd', 'Sydney', 'AU'],
].map(([id, name, country]) => ({ id: id!, name: name!, country: country! }))
