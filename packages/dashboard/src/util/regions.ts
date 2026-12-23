import { client } from '$src/pocketbase-client'
import { derived, get, writable, type Readable } from 'svelte/store'
import { outgoingOf, type OutgoingAddresses, type OutgoingRow } from './outgoingAddresses'
import { distinctRegions, DOCKER_REGION, type Region } from './regionGroups'
import type { EdgeRuntime } from './runningVersion'

export type { Region } from './regionGroups'

/**
 * Edge record id -> its region, from the mothership's `edge_regions` view (the only fleet data customers can read).
 * Views send no realtime events, so it's loaded once and refetched when an instance names an edge not in it.
 */
const edgeRegions = writable<Record<string, Region>>({})

const edgeRegionsLoaded = writable(false)

/** Edge record id -> what its instances run (runningVersion.ts), from the same view. */
const edgeRuntimes = writable<Record<string, EdgeRuntime>>({})

/** Edge record id -> its region and the addresses its instances' outgoing calls come from, from the same view. */
const edgeOutgoing = writable<Record<string, OutgoingRow & { region: string }>>({})

const REFETCH_MIN_MS = 30_000
let loaded = false
let inFlight: Promise<void> | undefined
let lastFetch = 0

type EdgeRegionRow = EdgeRuntime & OutgoingRow & { id: string; region: string; name: string; country: string }

const load = () => {
  if (inFlight) return inFlight
  lastFetch = Date.now()
  inFlight = client()
    .client.collection('edge_regions')
    .getFullList<EdgeRegionRow>()
    .then((rows) => {
      edgeRegions.set(Object.fromEntries(rows.map((r) => [r.id, { id: r.region, name: r.name, country: r.country }])))
      edgeOutgoing.set(Object.fromEntries(rows.map((r) => [r.id, r])))
      edgeRuntimes.set(
        Object.fromEntries(
          rows.map((r) => [
            r.id,
            { runtime: r.runtime ?? '', pocketone: r.pocketone ?? '', pocketbase: r.pocketbase ?? '' },
          ])
        )
      )
    })
    .catch((e) => console.error('Failed to load edge regions', e))
    .finally(() => {
      edgeRegionsLoaded.set(true)
      inFlight = undefined
    })
  return inFlight
}

/** The region an instance on `edgeId` runs in, or undefined while unknown. */
export const regionOfEdge = (edgeId: string | undefined): Readable<Region | undefined> => {
  if (!loaded) {
    loaded = true
    load()
  } else if (edgeId && !(edgeId in get(edgeRegions)) && Date.now() - lastFetch >= REFETCH_MIN_MS) {
    load() // a new edge, or an instance just moved to one we haven't seen
  }
  return derived(edgeRegions, ($edgeRegions) => (edgeId ? $edgeRegions[edgeId] : undefined))
}

/** What instances on `edgeId` run (runtime, PocketOne and PocketBase versions), or undefined while unknown. */
export const runtimeOfEdge = (edgeId: string | undefined): Readable<EdgeRuntime | undefined> => {
  regionOfEdge(edgeId) // loads (or refetches for a new edge) the shared view
  return derived(edgeRuntimes, ($edgeRuntimes) => (edgeId ? $edgeRuntimes[edgeId] : undefined))
}

/** Where outgoing calls come from in a region: the addresses of every edge in it. */
export const outgoingOfRegion = (region: string): Readable<OutgoingAddresses> =>
  derived(edgeOutgoing, ($rows) => outgoingOf(Object.values($rows).filter((r) => r.region === region)))

/**
 * Where an instance's outgoing calls come from: its edge's addresses. An instance with no edge predates edges and runs
 * in sfo.
 */
export const outgoingOfEdge = (edgeId: string | undefined): Readable<OutgoingAddresses> => {
  regionOfEdge(edgeId) // loads (or refetches for a new edge) the shared view
  if (!edgeId) return outgoingOfRegion(DOCKER_REGION)
  return derived(edgeOutgoing, ($rows) => outgoingOf($rows[edgeId] ? [$rows[edgeId]] : []))
}

/**
 * Edge record id -> region for every edge (loads the `edge_regions` view on first use). An instance with no edge
 * predates edges and runs in sfo.
 */
export const edgeRegionMap = (): Readable<Record<string, Region>> => {
  if (!loaded) {
    loaded = true
    load()
  }
  return edgeRegions
}

/** Whether an instance on edgeId runs on sfo-2 (an instance with no edge does). Undefined while regions load. */
export const isOnDockerServer = (map: Record<string, Region>, edgeId: string | undefined): boolean | undefined => {
  if (!edgeId) return true
  const r = map[edgeId]
  return r ? r.id === DOCKER_REGION : undefined
}

/**
 * Regions a new instance or a copy can be made in: every region with an edge but sfo-2's, from the same `edge_regions`
 * view. Edge health isn't visible to customers, so a region whose edges are all down still shows; the mothership
 * refuses the create with a "temporarily unavailable" message in that case. Undefined until the first load finishes.
 */
export const selectableRegions = (): Readable<Region[] | undefined> => {
  if (!loaded || Object.keys(get(edgeRegions)).length === 0) {
    loaded = true
    load() // also retries a load that ran before sign-in and came back empty
  }
  return derived([edgeRegions, edgeRegionsLoaded], ([$edgeRegions, $loaded]) =>
    $loaded ? distinctRegions(Object.values($edgeRegions)).filter((r) => r.id !== DOCKER_REGION) : undefined
  )
}
