<script lang="ts">
  import { page } from '$app/stores'
  import { LEGACY_SUNSET_BLOG, LEGACY_SUNSET_DATE } from '$lib/legacySunset'
  import { anyLegacy, instancesToMove } from '$lib/regionMove'
  import { DISCORD_URL } from '$lib/appEnv'
  import { edgeRegionMap, isOnDockerServer } from '$util/regions'
  import { globalInstancesStore } from '$util/stores'

  /**
   * Account-level notice: shown on every logged-in dashboard page while the user owns an instance still on sfo-2 (the
   * Docker server). Each one moves by Duplicate into a new region. It replaces the 0.22 notice: 0.22 and older
   * instances are on sfo-2 too and keep their retirement date here.
   */

  const NAMED_MAX = 4
  let expanded = false

  const regions = edgeRegionMap()
  $: affected = instancesToMove($globalInstancesStore, (i) => isOnDockerServer($regions, i.edge))
  $: currentId = $page.params?.instanceId
  $: current = affected.find((i) => i.id === currentId)
  $: others = affected.filter((i) => i !== current)
  $: cut = expanded || others.length <= NAMED_MAX + 1 ? others.length : NAMED_MAX
  $: listed = others.slice(0, cut)
  $: moreCount = others.length - cut
  const duplicateHref = (id: string) => `/instances/${id}/duplicate`
  const linkClass = 'text-primary hover:underline'
</script>

{#if affected.length > 0}
  <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="region-move">
    <wa-icon slot="icon" name="triangle-exclamation"></wa-icon>
    <strong>Move your instances off our sfo-2 server.</strong>
    {#if current && others.length === 0}
      Power this instance off, then <a href={duplicateHref(current.id)} class={linkClass}>duplicate it</a> into a new region.
    {:else}
      {#if current}<a href={duplicateHref(current.id)} class={linkClass}>This instance</a>{listed.length > 0
          ? ', '
          : ''}{/if}{#each listed as item, i (item.id)}{#if i > 0}{i === listed.length - 1 && moreCount === 0
            ? ' and '
            : ', '}{/if}<a href={duplicateHref(item.id)} class={linkClass}>{item.subdomain}</a
        >{/each}{#if moreCount > 0}{' and '}<button
          type="button"
          class="{linkClass} cursor-pointer"
          on:click={() => (expanded = true)}>{moreCount} more</button
        >{/if}
      {affected.length > 1 ? 'are' : 'is'} still there. Power each one off, then duplicate it into a new region.
    {/if}
    The copy runs the latest PocketBase. Test it, then rename the two so the copy takes the old name. The original stays as
    it is until you delete it.
    {#if anyLegacy(affected)}
      PocketHost is retiring PocketBase 0.22 and older on {LEGACY_SUNSET_DATE}.
      <a href={LEGACY_SUNSET_BLOG} class={linkClass}>Details</a>
    {/if}
    If you need help, please reach out on
    <a href={DISCORD_URL} class={linkClass} target="_blank" rel="noopener">Discord</a>.
  </wa-callout>
{/if}
