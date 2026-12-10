<script lang="ts">
  import { WORLD_DOTS } from '$src/lib/worldDots'
  import { REGION_COORDS, regionLabel, type Region } from '$util/regionGroups'

  interface Props {
    regions: Region[]
    latency: Record<string, number | undefined>
    value: string
    fastest: string | undefined
    onselect: (id: string) => void
  }

  let { regions, latency, value, fastest, onselect }: Props = $props()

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
    if (id) onselect(id)
  }
  const onpointermove = (e: PointerEvent) => (hover = nearest(e))

  // Name the hovered marker, else the selected one.
  let label = $derived(markers.find((m) => m.region.id === (hover ?? value)))

  const tone = (id: string) => {
    const ms = latency[id]
    if (ms === undefined) return 'fill-white/40'
    if (ms < 80) return 'fill-emerald-400'
    if (ms < 200) return 'fill-amber-300'
    return 'fill-red-400'
  }
  const title = (r: Region) => {
    const ms = latency[r.id]
    return `${regionLabel(r)}${ms !== undefined ? `, ${ms} ms` : ''}${r.id === fastest ? ' (fastest)' : ''}`
  }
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
  style:cursor={hover ? 'pointer' : 'default'}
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
  {#if label}
    <text
      x={label.x + (label.x > width - 30 ? -3 : 3)}
      y={label.y + 1.2}
      text-anchor={label.x > width - 30 ? 'end' : 'start'}
      class="fill-white"
      font-size="3.6"
      paint-order="stroke"
      stroke="rgb(0 0 0 / 0.8)"
      stroke-width="0.8">{title(label.region)}</text
    >
  {/if}
</svg>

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
