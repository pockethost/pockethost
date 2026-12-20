<script lang="ts">
  import InstanceVersion from '$components/InstanceVersion.svelte'
  import { page } from '$app/stores'
  import AlertBar from '$components/AlertBar.svelte'
  import DuplicateFindings from '$components/DuplicateFindings.svelte'
  import { findingsState } from '$lib/duplicateFindings'
  import InstanceDevModeBadge from '$components/InstanceDevModeBadge.svelte'
  import InstanceRegionBadge from '$components/InstanceRegionBadge.svelte'
  import InstanceDiskBadge from '$components/InstanceDiskBadge.svelte'
  import { INSTANCE_ADMIN_URL, INSTANCE_URL } from '$lib/appEnv'
  import { globalInstancesStore, patchGlobalInstance, upsertGlobalInstance } from '$util/stores'
  import { assert } from '@pockethost/server/common'
  import { instance } from './store'
  import { client } from '$src/pocketbase-client'
  import { type InstanceId } from '@pockethost/server/common'
  import Toggle from './Toggle.svelte'
  import { isInstanceFullyOff, isInstanceShuttingDown, reportPowerChangeError } from '$util/instancePower'

  let isReady = false
  let isLoading = false
  let isMissing = false
  let resolvedInstanceId: InstanceId | undefined

  const loadInstance = async (instanceId: InstanceId) => {
    isLoading = true
    isMissing = false

    try {
      const fetched = await client().getInstanceById(instanceId)
      if (resolvedInstanceId !== instanceId) return
      if (fetched) {
        upsertGlobalInstance(fetched)
      } else {
        isMissing = true
        isLoading = false
      }
    } catch {
      if (resolvedInstanceId === instanceId) {
        isMissing = true
        isLoading = false
      }
    }
  }

  $: {
    const { instanceId } = $page.params
    assert(instanceId)
    const id = instanceId as InstanceId
    const _instance = $globalInstancesStore[id]
    if (_instance) {
      instance.set(_instance)
      isReady = true
      isLoading = false
      isMissing = false
      resolvedInstanceId = id
    } else if (resolvedInstanceId !== id) {
      resolvedInstanceId = id
      isReady = false
      isMissing = false
      void loadInstance(id)
    }
  }

  $: ({ id } = $instance || {})
  $: isShuttingDown = $instance ? isInstanceShuttingDown($instance) : false
  $: isFullyOff = $instance ? isInstanceFullyOff($instance) : false
  $: copyStatus = $instance?.duplicateStatus || ''
  $: isUnfinishedCopy = copyStatus === 'copying' || copyStatus === 'failed'
  // A finished copy shows what the move checks found, until nothing is left to change or look at.
  $: checkState = copyStatus === 'ready' ? findingsState($instance) : 'none'
  $: showFindings =
    checkState === 'blocks' || checkState === 'check' || checkState === 'error' || checkState === 'checking'

  const { updateInstance } = client()

  const handlePowerChange = (id: InstanceId) => (isChecked: boolean) => {
    patchGlobalInstance(id, { power: isChecked })

    updateInstance({ id, fields: { power: isChecked } })
      .then(() => 'saved')
      .catch((error) => {
        patchGlobalInstance(id, { power: !isChecked })
        reportPowerChangeError(error)
      })
  }

  $: pathname = $page.url.pathname
  $: base = `/instances/${id}`
  $: isIndex = pathname === base || pathname === `${base}/`
  $: sectionActive = (section: string) => pathname.startsWith(`${base}/${section}`)

  // Two tabs: Settings (the index page, every setting as a section) and Logs. Duplicate, Rename and Delete are
  // actions in the ... menu; their pages highlight no tab.
  $: tabs = [
    { href: base, label: 'Settings', isActive: isIndex },
    { href: `${base}/logs`, label: 'Logs', isActive: sectionActive('logs') },
  ]

  $: instanceUrl = $instance ? INSTANCE_URL($instance) : ''
  let urlCopied = false
  const copyUrl = async () => {
    await navigator.clipboard.writeText(instanceUrl)
    urlCopied = true
    setTimeout(() => (urlCopied = false), 1500)
  }
</script>

<svelte:head>
  <title>{isReady ? $instance.subdomain : 'Instance'} - PocketHost</title>
</svelte:head>

{#if isReady}
  <div class="instance-shell mx-auto py-4 md:py-6">
    <a
      href="/dashboard"
      class="inline-flex items-center gap-1.5 text-sm text-white/50 hover:text-white transition-colors mb-3"
    >
      <wa-icon name="chevron-left" class="text-[0.6rem] opacity-60"></wa-icon>
      Instances
    </a>

    <header class="flex flex-col md:flex-row md:items-start justify-between gap-4">
      <div class="min-w-0">
        <h1 class="text-2xl md:text-3xl font-bold text-white break-words">{$instance.subdomain}</h1>
        <div class="flex flex-wrap items-center gap-2 mt-2">
          <span
            class="inline-flex items-center h-6 px-2 rounded-full text-xs font-medium leading-none text-white/60 border border-white/10 bg-white/5 shrink-0"
          >
            <InstanceVersion edge={$instance.edge} version={$instance.version} />
          </span>
          <InstanceRegionBadge edge={$instance.edge} />
          <InstanceDiskBadge instanceId={$instance.id} />
          {#if $instance.dev}
            <InstanceDevModeBadge href={`/instances/${$instance.id}#options`} />
          {/if}
          <button
            type="button"
            class="inline-flex items-center gap-1.5 h-6 px-2 rounded-md font-mono text-xs text-white/50 hover:text-white hover:bg-white/5 transition-colors min-w-0"
            title="Copy URL"
            onclick={copyUrl}
          >
            <span class="truncate">{instanceUrl}</span>
            <wa-icon name={urlCopied ? 'check' : 'copy'} class="text-[0.7rem] shrink-0"></wa-icon>
          </button>
        </div>
      </div>

      <div class="flex items-center gap-3 shrink-0">
        <wa-button href={INSTANCE_ADMIN_URL($instance)} target="_blank" variant="brand" size="s">
          <img slot="start" src="/images/pocketbase-logo.svg" alt="" class="w-4 h-4" />
          Open Admin
          <wa-icon slot="end" name="arrow-up-right-from-square" class="text-xs opacity-70"></wa-icon>
        </wa-button>
        <Toggle
          checked={$instance.power}
          loading={isShuttingDown}
          disabled={isShuttingDown || isUnfinishedCopy}
          onChange={handlePowerChange($instance.id)}
        />
        <wa-dropdown placement="bottom-end" class="instance-more-menu">
          <button
            slot="trigger"
            type="button"
            class="w-8 h-8 inline-flex items-center justify-center rounded-lg border border-white/10 text-white/70 hover:text-white hover:bg-white/5"
            aria-label="More actions"
          >
            <wa-icon name="ellipsis"></wa-icon>
          </button>
          <wa-dropdown-item><a href={`${base}/duplicate`}>Duplicate</a></wa-dropdown-item>
          <wa-dropdown-item><a href={`${base}/rename`}>Rename</a></wa-dropdown-item>
          <wa-dropdown-item><a href={`${base}/delete`} class="instance-menu-danger">Delete</a></wa-dropdown-item>
        </wa-dropdown>
      </div>
    </header>

    <nav class="instance-tabs mt-6 mb-6 border-b border-white/10 -mx-4 px-4 md:mx-0 md:px-0" aria-label="Instance">
      {#each tabs as tab (tab.label)}
        <a href={tab.href} class="instance-tab" class:instance-tab--active={tab.isActive}>{tab.label}</a>
      {/each}
    </nav>

    {#if copyStatus === 'copying' || copyStatus === 'failed' || isShuttingDown || isFullyOff}
      <div class="mb-6">
        {#if copyStatus === 'copying'}
          <AlertBar
            message="Copying files into this instance. You can power it on once the copy is ready. This page updates when it is done."
            type="info"
          />
        {:else if copyStatus === 'failed'}
          <AlertBar
            message={`This copy failed${$instance.duplicateError ? `: ${$instance.duplicateError}` : ''}. Delete it and duplicate again.`}
            type="error"
          />
        {:else if isShuttingDown}
          <AlertBar message="Shutting down instance. This usually takes a few seconds." type="warning" />
        {:else if isFullyOff}
          <AlertBar message="This instance is turned off and will not respond to requests." type="warning" />
        {/if}
      </div>
    {/if}

    {#if showFindings && $instance}
      <section class="mb-6 max-w-3xl rounded-xl border border-white/10 bg-black/20 p-4 flex flex-col gap-2">
        <h2 class="font-semibold">Move checks</h2>
        <p class="text-sm text-white/60">
          What PocketHost found when it copied this instance onto the newest PocketBase. Fix the copy, then check again.
        </p>
        <DuplicateFindings copy={$instance} adminUrl={INSTANCE_URL($instance).replace(/\/$/, '')} />
      </section>
    {/if}

    <div class:max-w-3xl={!sectionActive('logs')}>
      {#key pathname}
        <slot />
      {/key}
    </div>
  </div>
{:else if isLoading}
  <div class="max-w-4xl mx-auto py-4 md:py-8 text-white/70">Loading instance...</div>
{:else if isMissing}
  <div class="max-w-4xl mx-auto py-4 md:py-8 text-white/70">Instance not found</div>
{/if}

<style>
  :global(wa-dropdown-item a.instance-menu-danger) {
    color: rgb(248 113 113);
  }

  .instance-shell {
    max-width: 72rem;
  }

  .instance-tabs {
    display: flex;
    gap: 0.25rem;
    overflow-x: auto;
    scrollbar-width: none;
  }

  .instance-tab {
    padding: 0.625rem 0.875rem;
    margin-bottom: -1px;
    font-size: 0.875rem;
    font-weight: 500;
    color: rgb(255 255 255 / 0.6);
    border-bottom: 2px solid transparent;
    white-space: nowrap;
    transition:
      color 150ms,
      border-color 150ms;
  }

  .instance-tab:hover {
    color: #fff;
  }

  .instance-tab--active {
    color: #fff;
    border-bottom-color: var(--color-primary, #22c55e);
  }
</style>
