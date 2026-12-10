<script lang="ts">
  import { flagOf, groupRegions, initialRegion, regionLabel } from '$util/regionGroups'
  import { selectableRegions } from '$util/regions'

  interface Props {
    /** The chosen region slug (bindable). */
    value: string
    disabled?: boolean
  }

  let { value = $bindable(), disabled = false }: Props = $props()

  const regions = selectableRegions()
  let groups = $derived(groupRegions($regions ?? []))
  let picked = false

  // Preselect once the list arrives, unless the customer already chose.
  $effect(() => {
    if (!picked && $regions && $regions.length > 0 && !$regions.some((r) => r.id === value)) {
      value = initialRegion($regions)
    }
  })
</script>

<wa-select
  class="w-full"
  label="Region"
  hint="Where your instance runs. Pick the one closest to your users."
  {value}
  disabled={disabled || !$regions}
  placeholder={$regions ? 'Select a region' : 'Loading regions...'}
  oninput={(e: Event) => {
    picked = true
    value = (e.target as HTMLSelectElement).value
  }}
>
  {#each groups as group, i (group.continent)}
    {#if i > 0}<wa-divider></wa-divider>{/if}
    <small>{group.continent}</small>
    {#each group.regions as region (region.id)}
      <wa-option value={region.id} label={regionLabel(region)}>
        <span slot="start" aria-hidden="true">{flagOf(region.country)}</span>
        {regionLabel(region)}
      </wa-option>
    {/each}
  {/each}
</wa-select>
