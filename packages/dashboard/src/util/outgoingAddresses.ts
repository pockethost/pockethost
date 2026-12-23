/** The public addresses outgoing calls can come from: an edge's, or every edge's in a region. */
export type OutgoingAddresses = { ipv4: string[]; ipv6: string[] }

export type OutgoingRow = { outgoing_ipv4?: string; outgoing_ipv6?: string }

const distinct = (all: (string | undefined)[]) => [...new Set(all.filter((a): a is string => !!a))]

/** The addresses in edge_regions rows. Empty lists while the edges haven't reported any. */
export const outgoingOf = (rows: OutgoingRow[]): OutgoingAddresses => ({
  ipv4: distinct(rows.map((r) => r.outgoing_ipv4)),
  ipv6: distinct(rows.map((r) => r.outgoing_ipv6)),
})

export const allAddresses = (a: OutgoingAddresses | undefined) => (a ? [...a.ipv4, ...a.ipv6] : [])

/** "a", "a or b", "a, b or c" */
export const orList = (all: string[]) =>
  all.length < 2 ? (all[0] ?? '') : `${all.slice(0, -1).join(', ')} or ${all[all.length - 1]}`

/** What to do with n addresses, in words that fit how many there are. */
export const addressWords = (n: number) =>
  n > 2
    ? { either: 'A call can come from any of them. ', add: 'add all of them', change: 'addresses' }
    : n === 2
      ? { either: 'A call can come from either one. ', add: 'add both', change: 'addresses' }
      : { either: '', add: 'add it', change: 'address' }
