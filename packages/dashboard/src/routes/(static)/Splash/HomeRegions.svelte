<script lang="ts">
  import RegionMap from '$components/RegionMap.svelte'
  import { flagOf, groupRegions, PUBLIC_REGIONS, regionLabel } from '$util/regionGroups'
  import { monitorRegions } from '$util/regionMonitor'
  import { stickyFastest } from '$util/regionPing'
  import { onMount } from 'svelte'

  /** About 30 seconds of pings, then the numbers hold still. Visitors don't need a live feed forever. */
  const MAX_ROUNDS = 15
  const WARMUP_ROUNDS = 3

  const groups = groupRegions(PUBLIC_REGIONS)
  let latency = $state<Record<string, number | undefined>>({})
  let fastest = $state<string | undefined>()
  let chosen = $state<string | undefined>()
  let section: HTMLDivElement | undefined = $state()

  let fastestRegion = $derived(PUBLIC_REGIONS.find((r) => r.id === fastest))

  // Ping only once the section scrolls into view, so a visitor who never gets here sends nothing.
  onMount(() => {
    let stop: (() => void) | undefined
    const observer = new IntersectionObserver((entries) => {
      if (!entries.some((e) => e.isIntersecting)) return
      observer.disconnect()
      stop = monitorRegions(
        PUBLIC_REGIONS.map((r) => r.id),
        {
          maxRounds: MAX_ROUNDS,
          onPing: (id, ms) => (latency[id] = ms),
          onRound: (round) => {
            if (round >= WARMUP_ROUNDS) fastest = stickyFastest(latency, fastest)
          },
        }
      )
    })
    if (section) observer.observe(section)
    return () => {
      observer.disconnect()
      stop?.()
    }
  })

  const msTone = (id: string) => {
    const ms = latency[id]
    if (ms === undefined) return 'text-white/35'
    if (ms < 80) return 'text-emerald-400'
    if (ms < 200) return 'text-amber-300'
    return 'text-red-400'
  }
</script>

<div class="mx-auto mt-10 max-w-5xl" bind:this={section}>
  <p class="mb-3 h-6 text-center text-white/80">
    {#if fastestRegion}
      Fastest for you: {flagOf(fastestRegion.country)}
      {regionLabel(fastestRegion)}
      <span class="tabular-nums {msTone(fastestRegion.id)}">{latency[fastestRegion.id]} ms</span>
    {:else}
      <span class="text-white/50">Measuring from your browser…</span>
    {/if}
  </p>
  <div class="mx-auto max-w-4xl rounded-2xl border border-white/10 bg-black/30 p-4">
    <RegionMap
      regions={PUBLIC_REGIONS}
      {latency}
      value={chosen ?? fastest ?? ''}
      {fastest}
      onselect={(id) => (chosen = id)}
    />
  </div>

  <div class="mt-8 grid grid-cols-2 gap-x-8 gap-y-6 text-sm sm:grid-cols-3 lg:grid-cols-6">
    {#each groups as group (group.continent)}
      <div>
        <div class="mb-2 text-[0.6875rem] font-semibold uppercase tracking-wider text-white/40">
          {group.continent}
        </div>
        <ul class="space-y-1">
          {#each group.regions as region (region.id)}
            <li class="flex items-center gap-1.5 text-white/75">
              <span aria-hidden="true">{flagOf(region.country)}</span>
              <span class="min-w-0 flex-1 truncate">{regionLabel(region)}</span>
              <span class="tabular-nums text-xs {msTone(region.id)}">{latency[region.id] ?? ''}</span>
            </li>
          {/each}
        </ul>
      </div>
    {/each}
  </div>
</div>
