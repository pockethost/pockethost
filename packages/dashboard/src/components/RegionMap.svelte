<script lang="ts">
  import { WORLD_DOTS } from '$src/lib/worldDots'
  import { flagOf, REGION_COORDS, regionLabel, type Region } from '$util/regionGroups'

  interface Props {
    regions: Region[]
    /** Leave out for a plain map with no timings (the homepage). */
    latency?: Record<string, number | undefined>
    value?: string
    fastest?: string | undefined
    onselect?: (id: string) => void
  }

  let { regions, latency, value = '', fastest, onselect }: Props = $props()

  const { step, top, width, height, d } = WORLD_DOTS
  const at = ([lat, lon]: [number, number]) => ({ x: (lon + 180) / step, y: (top - lat) / step })

  // The selected region draws last, so it sits on top of close neighbors (sfo and sjc, lhr and man).
  let markers = $derived(
    regions
      .filter((r) => REGION_COORDS[r.id])
      .map((r) => ({ region: r, ...at(REGION_COORDS[r.id]!) }))
      .sort((a, b) => Number(a.region.id === value) - Number(b.region.id === value))
  )

  let svg: SVGSVGElement | undefined = $state()
  let hover = $state<string | undefined>()

  /** The marker nearest a pointer event, within a few map units. */
  const nearest = (e: MouseEvent) => {
    const ctm = svg?.getScreenCTM()
    if (!ctm) return undefined
    const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(ctm.inverse())
    let best: { id: string; d: number } | undefined
    for (const m of markers) {
      const d = Math.hypot(m.x - p.x, m.y - p.y)
      if (d < 5 && (!best || d < best.d)) best = { id: m.region.id, d }
    }
    return best?.id
  }
  const onclick = (e: MouseEvent) => {
    const id = nearest(e)
    if (id) onselect?.(id)
  }
  const onpointermove = (e: PointerEvent) => (hover = nearest(e))

  // Name the hovered marker, else the selected one.
  let label = $derived(markers.find((m) => m.region.id === (hover ?? value)))

  const tone = (id: string) => {
    if (!latency) return 'fill-emerald-400'
    const ms = latency[id]
    if (ms === undefined) return 'fill-white/40'
    if (ms < 80) return 'fill-emerald-400'
    if (ms < 200) return 'fill-amber-300'
    return 'fill-red-400'
  }
  const textTone = (id: string) => {
    const ms = latency?.[id]
    if (ms === undefined) return 'text-white/40'
    if (ms < 80) return 'text-emerald-400'
    if (ms < 200) return 'text-amber-300'
    return 'text-red-400'
  }
  const msText = (id: string) => (latency?.[id] !== undefined ? `${latency[id]} ms` : '–')
</script>

<!-- Clicks pick the nearest marker, so close neighbors (sfo and sjc, lhr and man) stay selectable. The region list
     above is the keyboard path, so the map is for pointers only. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<svg
  bind:this={svg}
  viewBox="-1 -1 {width + 2} {height + 2}"
  class="block w-full select-none"
  role="img"
  aria-label="Map of regions"
  {onclick}
  {onpointermove}
  onpointerleave={() => (hover = undefined)}
  style:cursor={hover && onselect ? 'pointer' : 'default'}
>
  <path {d} class="stroke-white/15" stroke-width="1" stroke-linecap="round" fill="none" />
  {#each markers as m (m.region.id)}
    {@const selected = m.region.id === value}
    {#if selected}
      <circle cx={m.x} cy={m.y} r="2" class="pulse {tone(m.region.id)}" />
      <circle cx={m.x} cy={m.y} r="2.1" fill="none" class="stroke-white" stroke-width="0.5" />
    {/if}
    <circle cx={m.x} cy={m.y} r={selected ? 1.5 : m.region.id === hover ? 1.5 : 1.1} class={tone(m.region.id)} />
  {/each}
</svg>

<!-- Outside the map, so it never covers markers. Always one line tall, so the layout doesn't jump on hover. -->
<div class="flex h-6 items-center gap-2 px-1 text-sm">
  {#if label}
    <span class="leading-none" aria-hidden="true">{flagOf(label.region.country)}</span>
    <span class="min-w-0 truncate text-white/85">{regionLabel(label.region)}</span>
    {#if label.region.id === fastest}
      <span class="text-xs text-emerald-300">Fastest</span>
    {/if}
    {#if latency}
      <span class="ml-auto tabular-nums {textTone(label.region.id)}">{msText(label.region.id)}</span>
    {/if}
  {/if}
</div>

<style>
  .pulse {
    transform-box: fill-box;
    transform-origin: center;
    animation: pulse 1.6s ease-out infinite;
  }
  @keyframes pulse {
    from {
      opacity: 0.6;
      transform: scale(1);
    }
    to {
      opacity: 0;
      transform: scale(3);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pulse {
      animation: none;
      opacity: 0.35;
    }
  }
</style>
