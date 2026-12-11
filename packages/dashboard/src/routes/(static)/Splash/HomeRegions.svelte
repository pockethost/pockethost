<script lang="ts">
  import RegionMap from '$components/RegionMap.svelte'
  import { flagOf, groupRegions, PUBLIC_REGIONS, regionLabel } from '$util/regionGroups'

  const groups = groupRegions(PUBLIC_REGIONS)
</script>

<div class="mx-auto mt-10 max-w-5xl">
  <div class="mx-auto max-w-4xl rounded-2xl border border-white/10 bg-black/30 p-4">
    <RegionMap regions={PUBLIC_REGIONS} />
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
              <span class="min-w-0 truncate">{regionLabel(region)}</span>
            </li>
          {/each}
        </ul>
      </div>
    {/each}
  </div>
</div>
