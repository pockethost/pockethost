<script lang="ts">
  import InstanceVersion from '$components/InstanceVersion.svelte'
  import { goto } from '$app/navigation'
  import { INSTANCE_ADMIN_URL, INSTANCE_HOST, INSTANCE_URL } from '$lib/appEnv'
  import { client } from '$src/pocketbase-client'
  import { globalInstancesStore, patchGlobalInstance } from '$util/stores'
  import InstanceFavoriteButton from '$components/InstanceFavoriteButton.svelte'
  import Toggle from '../instances/[instanceId]/Toggle.svelte'
  import { flagOf } from '$util/regionGroups'
  import {
    getInstanceRuntimeState,
    isInstanceShuttingDown,
    reportPowerChangeError,
    runtimeStateLabel,
    type InstanceRuntimeState,
  } from '$util/instancePower'
  import { migratedTo } from '$lib/regionMove'
  import { edgeRegionMap, isOnDockerServer, regionOfEdge } from '$util/regions'
  import type { InstanceFields } from '@pockethost/server/common'

  export let instance: InstanceFields
  export let isFavorite = false
  export let onToggleFavorite: () => void = () => {}

  $: isShuttingDown = isInstanceShuttingDown(instance)

  // on sfo-2 (the Docker server): the instance has no region yet
  const regionMap = edgeRegionMap()
  // (an original whose copy has taken over has nowhere to go: it waits, powered off, until it's deleted)
  $: onDocker = isOnDockerServer($regionMap, instance.edge) === true && !migratedTo($globalInstancesStore, instance)
  $: region = regionOfEdge(instance.edge)
  $: state = getInstanceRuntimeState(instance)

  const stateStyle: Record<InstanceRuntimeState, { dot: string; text: string }> = {
    running: { dot: 'bg-green-400 animate-pulse', text: 'text-green-400' },
    sleeping: { dot: 'bg-gray-400', text: 'text-white/55' },
    starting: { dot: 'bg-yellow-400 animate-pulse', text: 'text-yellow-400' },
    vacuuming: { dot: 'bg-sky-400 animate-pulse', text: 'text-sky-400' },
    failed: { dot: 'bg-red-400', text: 'text-red-400' },
    off: { dot: 'bg-white/25', text: 'text-white/45' },
  }

  const { updateInstance } = client()

  const handlePowerChange = (power: boolean) => {
    patchGlobalInstance(instance.id, { power })

    updateInstance({ id: instance.id, fields: { power } }).catch((error) => {
      patchGlobalInstance(instance.id, { power: !power })
      reportPowerChangeError(error)
    })
  }

  const openAdmin = (e: Event) => {
    e.stopPropagation()
  }

  const openInstance = () => {
    goto(`/instances/${instance.id}`)
  }

  const onKeydown = (e: KeyboardEvent) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      openInstance()
    }
  }
</script>

<!-- div, not button — avoids WA focus ring + invalid <a> inside <button> -->
<div
  class="flex flex-col w-full text-left cursor-pointer transition rounded-xl border border-white/10 bg-white/[0.03] md:hover:border-white/20 md:hover:bg-white/[0.05] outline-none focus-visible:ring-2 focus-visible:ring-white/25"
  role="link"
  tabindex="0"
  onclick={openInstance}
  onkeydown={onKeydown}
>
  <div class="flex flex-col gap-3 p-4 flex-1 min-w-0">
    <div class="flex items-start gap-2 min-w-0">
      <div class="flex-1 min-w-0">
        <div class="text-base font-semibold leading-tight truncate" title={instance.subdomain}>
          {instance.subdomain}
        </div>
        <a
          href={INSTANCE_URL(instance)}
          target="_blank"
          rel="noopener noreferrer"
          onclick={(e) => e.stopPropagation()}
          class="mt-1 inline-flex items-center gap-1 max-w-full text-xs text-white/45 hover:text-white/80"
          title="Open the site in a new tab"
        >
          <span class="truncate">{INSTANCE_HOST(instance)}</span>
          <wa-icon name="arrow-up-right-from-square" class="shrink-0 text-[0.625rem]"></wa-icon>
        </a>
      </div>
      <div class="flex items-center gap-2 shrink-0" onclick={(e) => e.stopPropagation()}>
        <InstanceFavoriteButton {isFavorite} onToggle={onToggleFavorite} />
        <Toggle
          checked={instance.power}
          loading={isShuttingDown}
          disabled={isShuttingDown}
          onText=""
          offText=""
          onChange={handlePowerChange}
        />
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-xs text-white/60">
      {#if onDocker}
        <a
          href="/move/{instance.id}"
          onclick={(e) => e.stopPropagation()}
          class="inline-flex items-center h-6 px-2 rounded-full font-semibold leading-none text-warning border border-warning/40 bg-warning/10 hover:bg-warning/20"
          title="This instance doesn't have a region yet. Copy it into one."
        >
          Choose Region
        </a>
      {:else if $region}
        <span class="inline-flex items-center gap-1.5 whitespace-nowrap">
          <span aria-hidden="true">{flagOf($region.country)}</span>{$region.name || $region.id}
        </span>
      {/if}
      <span class="inline-flex items-center whitespace-nowrap">
        <InstanceVersion edge={instance.edge} version={instance.version} />
      </span>
    </div>
  </div>

  <div class="flex items-center justify-between gap-3 px-4 py-2.5 border-t border-white/5 text-xs">
    <span class="inline-flex items-center gap-1.5 font-medium {stateStyle[state].text}">
      <span class="w-1.5 h-1.5 rounded-full {stateStyle[state].dot}"></span>
      {runtimeStateLabel[state]}
    </span>
    <a
      href={INSTANCE_ADMIN_URL(instance)}
      target="_blank"
      onclick={openAdmin}
      class="inline-flex items-center gap-1.5 font-medium text-white/60 hover:text-white"
      title="Open the PocketBase admin"
    >
      <img src="/images/pocketbase-logo.svg" alt="" class="w-3.5 h-3.5" />
      Admin
    </a>
  </div>
</div>
