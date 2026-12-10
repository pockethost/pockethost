<script lang="ts">
  import { flagOf, groupRegions, initialRegion, regionLabel, type Region } from '$util/regionGroups'
  import { createLatencyWindow, pingRegion, stickyFastest } from '$util/regionPing'
  import { selectableRegions } from '$util/regions'
  import RegionMap from './RegionMap.svelte'
  import { onDestroy } from 'svelte'

  interface Props {
    /** The chosen region slug (bindable). */
    value: string
    disabled?: boolean
  }

  let { value = $bindable(), disabled = false }: Props = $props()

  const regions = selectableRegions()
  let groups = $derived(groupRegions($regions ?? []))
  let selected = $derived(($regions ?? []).find((r) => r.id === value))

  /** Average round trip per region in ms over its last 10 pings; undefined = no answer (yet). */
  let latency = $state<Record<string, number | undefined>>({})
  let sweeping = $state(true)
  let fastest = $state<string | undefined>()
  /** The customer chose a region, so the fastest region no longer replaces it. */
  let picked = $state(false)
  let open = $state(false)
  let root: HTMLDivElement | undefined = $state()

  // Preselect sfo (or the first region) as soon as the list arrives, then keep pinging every region while this page is
  // open.
  let started = false
  $effect(() => {
    const list = $regions
    if (!list || list.length === 0 || started) return
    started = true
    if (!list.some((r) => r.id === value)) value = initialRegion(list)
    monitor(list)
  })

  /** A few regions at a time, so pings don't queue behind each other and skew the numbers. */
  const CONCURRENCY = 4
  /** Each region is pinged about this often. */
  const ROUND_MS = 2000
  /** Rounds before the averages are worth showing: one to open each connection, two to measure. */
  const WARMUP_ROUNDS = 3

  const win = createLatencyWindow(10)
  let alive = true
  onDestroy(() => (alive = false))
  const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

  const monitor = async (list: Region[]) => {
    for (let round = 1; alive; round++) {
      if (document.hidden) {
        await sleep(500)
        round--
        continue
      }
      const start = performance.now()
      const queue = [...list]
      await Promise.all(
        Array.from({ length: CONCURRENCY }, async () => {
          for (let r = queue.shift(); r && alive; r = queue.shift()) {
            latency[r.id] = win.add(r.id, await pingRegion(r.id))
          }
        })
      )
      if (round >= WARMUP_ROUNDS) {
        sweeping = false
        fastest = stickyFastest(latency, fastest)
        if (!picked && fastest) value = fastest
      }
      await sleep(Math.max(0, ROUND_MS - (performance.now() - start)))
    }
  }

  const choose = (id: string) => {
    picked = true
    value = id
    open = false
  }

  const msLabel = (id: string) => {
    const ms = latency[id]
    if (ms !== undefined) return `${ms} ms`
    return sweeping ? '…' : '–'
  }

  const msTone = (id: string) => {
    const ms = latency[id]
    if (ms === undefined) return 'text-white/35'
    if (ms < 80) return 'text-emerald-400'
    if (ms < 200) return 'text-amber-300'
    return 'text-red-400'
  }

  const onWindowClick = (e: MouseEvent) => {
    if (open && root && !root.contains(e.target as Node)) open = false
  }
  const onKeydown = (e: KeyboardEvent) => {
    if (e.key === 'Escape') open = false
  }
</script>

<svelte:window onclick={onWindowClick} onkeydown={onKeydown} />

<div bind:this={root}>
  <div class="mb-1.5 text-sm font-medium text-white/80">Region</div>

  <button
    type="button"
    class="flex w-full items-center gap-3 rounded-lg border border-white/15 bg-black/35 px-3.5 h-11 text-left text-[0.9375rem] text-white transition-colors hover:border-white/25 focus:outline-none focus-visible:border-[#1eb854] disabled:opacity-50"
    aria-haspopup="listbox"
    aria-expanded={open}
    disabled={disabled || !$regions}
    onclick={() => (open = !open)}
  >
    {#if selected}
      <span class="text-lg leading-none" aria-hidden="true">{flagOf(selected.country)}</span>
      <span class="min-w-0 flex-1 truncate">{regionLabel(selected)}</span>
      {#if !picked && !sweeping && value === fastest}
        <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-xs text-emerald-300">Fastest for you</span>
      {/if}
      <span class="tabular-nums text-sm {msTone(selected.id)}">{msLabel(selected.id)}</span>
    {:else}
      <span class="flex-1 text-white/45">{$regions ? 'Select a region' : 'Loading regions…'}</span>
    {/if}
    <wa-icon name={open ? 'chevron-up' : 'chevron-down'} class="text-white/50"></wa-icon>
  </button>

  {#if open}
    <div
      class="mt-1 max-h-72 overflow-y-auto rounded-lg border border-white/15 bg-[#111]/[0.98] py-1 shadow-[0_12px_32px_rgb(0_0_0/0.45)]"
      role="listbox"
      aria-label="Region"
    >
      {#each groups as group (group.continent)}
        <div class="px-3.5 pt-2.5 pb-1 text-[0.6875rem] font-semibold uppercase tracking-wider text-white/40">
          {group.continent}
        </div>
        {#each group.regions as region (region.id)}
          <button
            type="button"
            role="option"
            aria-selected={region.id === value}
            class="flex w-full items-center gap-3 px-3.5 py-2 text-left text-[0.9375rem] text-white/85 hover:bg-white/[0.08] {region.id ===
            value
              ? 'bg-emerald-500/15 text-white'
              : ''}"
            onclick={() => choose(region.id)}
          >
            <span class="text-lg leading-none" aria-hidden="true">{flagOf(region.country)}</span>
            <span class="min-w-0 flex-1 truncate">{regionLabel(region)}</span>
            {#if region.id === fastest}
              <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-xs text-emerald-300">Fastest</span>
            {/if}
            <span class="w-14 text-right tabular-nums text-sm {msTone(region.id)}">{msLabel(region.id)}</span>
          </button>
        {/each}
      {/each}
    </div>
  {/if}

  {#if $regions && $regions.length > 0}
    <div class="mt-3 rounded-lg border border-white/10 bg-black/20 p-2">
      <RegionMap regions={$regions} {latency} {value} {fastest} onselect={choose} />
    </div>
  {/if}

  {#if sweeping}
    <p class="mt-1.5 text-sm text-white/50">Finding the fastest region from your browser…</p>
  {/if}
</div>
