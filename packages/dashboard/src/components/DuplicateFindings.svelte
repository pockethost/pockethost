<script lang="ts">
  import { client } from '$src/pocketbase-client'
  import {
    findingsState,
    findingWhere,
    fixedInAdmin,
    isOutgoing,
    moreCount,
    sortedFindings,
  } from '$lib/duplicateFindings'
  import { allAddresses, orList } from '$util/outgoingAddresses'
  import { outgoingOfEdge, regionOfEdge } from '$util/regions'
  import { upsertGlobalInstance } from '$util/stores'
  import type { InstanceFields } from '@pockethost/server/common'

  /**
   * What the move checks (pocketone check) found in a copy made with Duplicate: each finding with where it is, what's
   * wrong, how to fix it, and a link to its section of the guide. "Check again" asks the copy's edge to run the checks
   * again after the owner changed the copy. Used by the move wizard's Check step and the Duplicate page.
   */

  export let copy: InstanceFields
  /** The copy's address, for links into its Admin (json-1mb is fixed there). */
  export let adminUrl = ''
  /** Shown by the move wizard: the copy is moving to another server, not only to the newest PocketBase. */
  export let moving = false

  const { requestDuplicateCheck } = client()

  $: state = findingsState(copy)
  $: report = copy.duplicateFindings
  $: list = sortedFindings(report)
  $: more = moreCount(report)

  // Where the copy's own calls come from, for the outgoing-calls finding (which names no address: it's PocketOne's).
  $: moved = moving || list.some(isOutgoing)
  $: copyRegion = regionOfEdge(copy.edge)
  $: copyOutgoing = outgoingOfEdge(copy.edge)
  $: callsFrom = orList(allAddresses($copyOutgoing))

  let busy = false
  let error = ''
  const checkAgain = async () => {
    busy = true
    error = ''
    try {
      const { instance } = await requestDuplicateCheck(copy.id)
      upsertGlobalInstance(instance)
    } catch (e) {
      error = client()
        .parseError(e as Error)
        .join('\n')
    } finally {
      busy = false
    }
  }
</script>

<div class="flex flex-col gap-3" data-testid="duplicate-findings">
  {#if state === 'checking'}
    <p class="text-sm text-white/70 flex items-center gap-2">
      <wa-spinner></wa-spinner> Checking {copy.subdomain} again… It's stopped for a few seconds while its files and database
      are read.
    </p>
  {:else if state === 'clear'}
    <p class="text-sm flex items-center gap-2">
      <wa-icon name="circle-check" class="text-green-500"></wa-icon>
      <span class="text-white/70">No known problems found.</span>
    </p>
    <p class="text-xs text-white/50">
      The check looks for known patterns only. Test the copy yourself in a later step.
    </p>
  {:else if state === 'error' && list.length === 0}
    <p class="text-sm text-warning">The check didn't finish: {report?.error}</p>
  {/if}

  {#if state !== 'checking' && list.length > 0}
    {#if state === 'blocks'}
      <p class="text-sm text-warning">
        {copy.subdomain} isn't expected to work until these are changed.
      </p>
    {:else}
      <p class="text-sm text-white/70">
        These might not work the same {moved ? 'after the move' : 'on the newest PocketBase'}. Look at each one.
      </p>
    {/if}
    <ul class="flex flex-col gap-2">
      {#each list as f, i (i)}
        {@const where = findingWhere(f)}
        <li class="rounded-lg border border-white/10 bg-black/30 p-3 flex flex-col gap-1">
          <div class="flex flex-wrap items-center gap-2 text-xs">
            {#if f.severity === 'blocks'}
              <span class="rounded px-1.5 py-0.5 bg-red-500/20 text-red-300 font-semibold">Must change</span>
            {:else}
              <span class="rounded px-1.5 py-0.5 bg-white/10 text-white/70 font-semibold">Look at this</span>
            {/if}
            {#if where}<code class="text-white/60">{where}</code>{/if}
          </div>
          <p class="text-sm text-white/80">{f.what}</p>
          <p class="text-sm text-white/60">{f.fix}</p>
          {#if isOutgoing(f) && callsFrom}
            <p class="text-sm text-white/80 break-words">
              In {$copyRegion?.name || 'its new region'}, calls come from {callsFrom}.
            </p>
          {/if}
          <div class="flex flex-wrap gap-3 text-sm">
            {#if f.doc}
              <a href={f.doc} target="_blank" rel="noopener" class="text-primary hover:underline">How to fix this</a>
            {/if}
            {#if fixedInAdmin(f) && adminUrl}
              <a href="{adminUrl}/_/" target="_blank" rel="noopener" class="text-primary hover:underline"
                >Open {copy.subdomain}'s Admin</a
              >
            {/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if more > 0}
      <p class="text-xs text-white/50">
        {more} more like these aren't listed. Run <code>pocketone check</code> in your project folder to see all of them.
      </p>
    {/if}
    {#if report?.error}
      <p class="text-xs text-white/50">Part of the check didn't run: {report.error}</p>
    {/if}
  {/if}

  {#if state !== 'checking' && state !== 'none'}
    <div class="flex flex-wrap items-center gap-2">
      <wa-button variant="neutral" size="small" loading={busy} disabled={busy} onclick={checkAgain}
        >Check again</wa-button
      >
      {#if report?.at}
        <span class="text-xs text-white/40">Last checked {new Date(report.at).toLocaleString()}</span>
      {/if}
    </div>
  {/if}
  {#if error}
    <p class="text-sm text-warning">{error}</p>
  {/if}
</div>
