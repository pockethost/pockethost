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
  const duplicateHref = (id: string) => `/move/${id}`
  const linkClass = 'text-primary hover:underline'
</script>

{#if affected.length > 0}
  <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="region-move">
    <wa-icon slot="icon" name="triangle-exclamation"></wa-icon>
    <strong>Choose a region for your instances.</strong>
    {#if current && others.length === 0}
      <a href={duplicateHref(current.id)} class={linkClass}>Choose a region</a> for this instance.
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
      {affected.length > 1 ? "don't" : "doesn't"} have a region yet. We copy each one into the region you pick.
    {/if}
    The copy runs the latest PocketBase. After you test it, it takes over the name and custom domain, and the original is
    kept, powered off, until you delete it.
    {#if anyLegacy(affected)}
      PocketHost is retiring PocketBase 0.22 and older on {LEGACY_SUNSET_DATE}.
      <a href={LEGACY_SUNSET_BLOG} class={linkClass}>Details</a>
    {/if}
    If you need help, please reach out on
    <a href={DISCORD_URL} class={linkClass} target="_blank" rel="noopener">Discord</a>.
  </wa-callout>
{/if}
