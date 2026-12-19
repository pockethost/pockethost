<script lang="ts">
  import InstanceVersion from '$components/InstanceVersion.svelte'
  import { goto } from '$app/navigation'
  import { INSTANCE_ADMIN_URL, INSTANCE_URL } from '$lib/appEnv'
  import { client } from '$src/pocketbase-client'
  import { globalInstancesStore, patchGlobalInstance } from '$util/stores'
  import InstanceFavoriteButton from '$components/InstanceFavoriteButton.svelte'
  import Toggle from '../instances/[instanceId]/Toggle.svelte'
  import InstanceRuntimeBadge from '$components/InstanceRuntimeBadge.svelte'
  import InstanceRegionBadge from '$components/InstanceRegionBadge.svelte'
  import { isInstanceShuttingDown, reportPowerChangeError } from '$util/instancePower'
  import { migratedTo } from '$lib/regionMove'
  import { edgeRegionMap, isOnDockerServer } from '$util/regions'
  import type { InstanceFields } from '@pockethost/server/common'

  export let instance: InstanceFields
  export let isFavorite = false
  export let onToggleFavorite: () => void = () => {}

  $: isShuttingDown = isInstanceShuttingDown(instance)

  // on sfo-2 (the Docker server): the instance has no region yet
  const regionMap = edgeRegionMap()
  // (an original whose copy has taken over has nowhere to go: it waits, powered off, until it's deleted)
  $: onDocker = isOnDockerServer($regionMap, instance.edge) === true && !migratedTo($globalInstancesStore, instance)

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
  class="flex-1 w-full text-left cursor-pointer transition border border-white/10 rounded-xl shadow-md bg-black/40 md:hover:border-white/20 md:hover:bg-black/50 outline-none focus-visible:ring-2 focus-visible:ring-white/25"
  role="link"
  tabindex="0"
  onclick={openInstance}
  onkeydown={onKeydown}
>
  <div class="w-full flex flex-row items-center justify-between gap-4 p-4 min-h-[5.5rem]">
    <div class="flex flex-col items-start gap-2 flex-1 min-w-0 relative">
      <div class="flex items-center gap-1.5 w-full min-w-0">
        <div onclick={(e) => e.stopPropagation()}>
          <InstanceFavoriteButton {isFavorite} onToggle={onToggleFavorite} />
        </div>
        <span class="text-xl text-start font-semibold truncate min-w-0">
          {instance.cname ? instance.cname : instance.subdomain}
        </span>
        <a
          href={INSTANCE_URL(instance)}
          target="_blank"
          rel="noopener noreferrer"
          onclick={(e) => e.stopPropagation()}
          class="shrink-0 mr-auto text-xs text-white/35 hover:text-white/70"
          title="Open the site in a new tab"
          aria-label="Open the site in a new tab"
        >
          <wa-icon name="arrow-up-right-from-square"></wa-icon>
        </a>
      </div>

      <div class="flex flex-nowrap items-center gap-1 min-w-0">
        <a
          href={INSTANCE_ADMIN_URL(instance)}
          target="_blank"
          onclick={openAdmin}
          class="shrink-0 pr-2 py-0.5 rounded-full text-xs hover:underline font-medium flex gap-2 items-center"
          title="Open Admin"
        >
          <img src="/images/pocketbase-logo.svg" alt="PocketBase Logo" class="w-4 h-4" /> Admin
        </a>
        <p
          class="shrink-0 px-2 py-0.5 rounded-full text-xs font-medium bg-gray-500/20 text-gray-400 border border-gray-500/30"
        >
          <span><InstanceVersion edge={instance.edge} version={instance.version} /></span>
        </p>
        {#if onDocker}
          <a
            href="/move/{instance.id}"
            onclick={(e) => e.stopPropagation()}
            class="shrink-0 inline-flex items-center h-6 px-2 rounded-full text-xs font-semibold leading-none text-warning border border-warning/40 bg-warning/10 hover:bg-warning/20"
            title="This instance doesn't have a region yet. Copy it into one."
          >
            Choose Region
          </a>
        {:else}
          <InstanceRegionBadge edge={instance.edge} />
        {/if}
      </div>
      <div class="flex items-center min-h-5">
        <InstanceRuntimeBadge {instance} />
      </div>
    </div>

    <div class="flex flex-shrink-0 self-center min-w-[10.5rem] justify-end" onclick={(e) => e.stopPropagation()}>
      <Toggle
        checked={instance.power}
        loading={isShuttingDown}
        disabled={isShuttingDown}
        onChange={handlePowerChange}
      />
    </div>
  </div>
</div>
