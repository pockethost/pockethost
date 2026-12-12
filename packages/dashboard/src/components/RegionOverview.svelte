<script lang="ts">
  import RegionMap from '$components/RegionMap.svelte'
  import { flagOf, groupRegions, PUBLIC_REGIONS, regionLabel } from '$util/regionGroups'

  interface Props {
    /** Six list columns on large screens (the homepage). Docs pages are narrower and use three. */
    wide?: boolean
  }

  let { wide = false }: Props = $props()

  const groups = groupRegions(PUBLIC_REGIONS)
</script>

<div class="not-prose">
  <div class="rounded-2xl border border-white/10 bg-black/30 p-4 {wide ? 'mx-auto max-w-4xl' : ''}">
    <RegionMap regions={PUBLIC_REGIONS} />
  </div>

  <div class="mt-8 grid grid-cols-2 gap-x-8 gap-y-6 text-sm sm:grid-cols-3 {wide ? 'lg:grid-cols-6' : ''}">
    {#each groups as group (group.continent)}
      <div>
        <div class="mb-2 text-[0.6875rem] font-semibold uppercase tracking-wider text-white/40">
          {group.continent}
        </div>
        <ul class="space-y-1">
          {#each group.regions as region (region.id)}
            <li class="flex items-center gap-1.5 text-white/75">
              <span aria-hidden="true">{flagOf(region.country)}</span>
              <span class="min-w-0 truncate">{regionLabel(region)}</span>
            </li>
          {/each}
        </ul>
      </div>
    {/each}
  </div>
</div>
