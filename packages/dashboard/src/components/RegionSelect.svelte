<script lang="ts">
  import { flagOf, groupRegions, initialRegion, regionLabel, type Region } from '$util/regionGroups'
  import { bestPing, fastestRegion, pingRegion } from '$util/regionPing'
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

  /** Round trip per region in ms; undefined = no answer (yet). */
  let latency = $state<Record<string, number | undefined>>({})
  let sweeping = $state(true)
  let fastest = $state<string | undefined>()
  /** The customer chose a region, so the sweep doesn't override it. */
  let picked = $state(false)
  let open = $state(false)
  let root: HTMLDivElement | undefined = $state()

  // Preselect sfo (or the first region) as soon as the list arrives, then ping every region once.
  let swept = false
  $effect(() => {
    const list = $regions
    if (!list || list.length === 0 || swept) return
    swept = true
    if (!list.some((r) => r.id === value)) value = initialRegion(list)
    sweep(list)
  })

  /** A few regions at a time, so pings don't queue behind each other and skew the numbers. */
  const SWEEP_CONCURRENCY = 4

  const sweep = async (list: Region[]) => {
    await pingRegion(list[0]!.id) // warm up DNS and the TLS connection the probes share
    const queue = [...list, ...list] // second pass retries regions whose pings all failed the first time
    const seen = new Set<string>()
    await Promise.all(
      Array.from({ length: SWEEP_CONCURRENCY }, async () => {
        for (let r = queue.shift(); r; r = queue.shift()) {
          if (seen.has(r.id) && latency[r.id] !== undefined) continue
          seen.add(r.id)
          latency[r.id] = (await bestPing(r.id)) ?? latency[r.id]
        }
      })
    )
    sweeping = false
    fastest = fastestRegion(latency)
    if (!picked && fastest) value = fastest
  }

  // Live latency for the selected region, once a second, after the sweep.
  let busy = false
  const tick = setInterval(async () => {
    if (sweeping || busy || !value || document.hidden) return
    busy = true
    const id = value
    const ms = await pingRegion(id)
    if (ms !== undefined) latency[id] = ms // keep the last reading through a dropped ping
    busy = false
  }, 1000)
  onDestroy(() => clearInterval(tick))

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
