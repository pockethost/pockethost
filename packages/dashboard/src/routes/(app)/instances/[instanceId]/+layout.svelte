<script lang="ts">
  import { page } from '$app/stores'
  import AlertBar from '$components/AlertBar.svelte'
  import InstanceDevModeBadge from '$components/InstanceDevModeBadge.svelte'
  import InstanceRuntimeBadge from '$components/InstanceRuntimeBadge.svelte'
  import InstanceRegionBadge from '$components/InstanceRegionBadge.svelte'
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
  $: isOverviewActive = pathname === base || pathname === `${base}/`
  $: sectionActive = (section: string) => pathname.startsWith(`${base}/${section}`)

  type NavItem = { href: string; label: string; icon: string; danger?: boolean; isActive: boolean }

  $: settingsGroups = [
    {
      title: 'General',
      items: [
        { href: `${base}/version`, label: 'Version', icon: 'code-branch', isActive: sectionActive('version') },
        { href: `${base}/domain`, label: 'Custom Domain', icon: 'globe', isActive: sectionActive('domain') },
        { href: `${base}/dev`, label: 'Dev Mode', icon: 'code', isActive: sectionActive('dev') },
        {
          href: `${base}/admin-sync`,
          label: 'Admin Sync',
          icon: 'arrows-rotate',
          isActive: sectionActive('admin-sync'),
        },
        {
          href: `${base}/auto-vacuum`,
          label: 'Auto Vacuum',
          icon: 'broom',
          isActive: sectionActive('auto-vacuum'),
        },
        { href: `${base}/ftp`, label: 'SFTP', icon: 'folder-open', isActive: sectionActive('ftp') },
      ],
    },
    {
      title: 'Manage',
      items: [
        { href: `${base}/duplicate`, label: 'Duplicate', icon: 'copy', isActive: sectionActive('duplicate') },
        { href: `${base}/rename`, label: 'Rename', icon: 'pen', isActive: sectionActive('rename') },
        {
          href: `${base}/delete`,
          label: 'Delete',
          icon: 'trash',
          danger: true,
          isActive: sectionActive('delete'),
        },
      ],
    },
  ] satisfies { title: string; items: NavItem[] }[]

  $: isSettingsActive = settingsGroups.some((g) => g.items.some((i) => i.isActive))

  $: tabs = [
    { href: base, label: 'Overview', isActive: isOverviewActive },
    { href: `${base}/logs`, label: 'Logs', isActive: sectionActive('logs') },
    { href: `${base}/secrets`, label: 'Secrets', isActive: sectionActive('secrets') },
    { href: `${base}/webhooks`, label: 'Webhooks', isActive: sectionActive('webhooks') },
    { href: `${base}/version`, label: 'Settings', isActive: isSettingsActive },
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
    <nav class="flex items-center gap-1.5 text-sm text-white/50 mb-3" aria-label="Breadcrumb">
      <a href="/dashboard" class="hover:text-white transition-colors">Instances</a>
      <wa-icon name="chevron-right" class="text-[0.6rem] opacity-60"></wa-icon>
      <span class="text-white/80 truncate">{$instance.subdomain}</span>
    </nav>

    <header class="flex flex-col md:flex-row md:items-start justify-between gap-4">
      <div class="min-w-0">
        <h1 class="text-2xl md:text-3xl font-bold text-white break-words">{$instance.subdomain}</h1>
        <div class="flex flex-wrap items-center gap-2 mt-2">
          <InstanceRuntimeBadge instance={$instance} />
          <a
            href={`/instances/${$instance.id}/version`}
            class="inline-flex items-center h-6 px-2 rounded-full text-xs font-medium leading-none text-white/60 border border-white/10 bg-white/5 hover:border-white/20 hover:text-white/80 transition-colors shrink-0"
          >
            v{$instance.version}
          </a>
          <InstanceRegionBadge edge={$instance.edge} />
          {#if $instance.dev}
            <InstanceDevModeBadge href={`/instances/${$instance.id}/dev`} />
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

    {#if isSettingsActive}
      <div class="flex flex-col md:flex-row gap-6 md:gap-10">
        <aside class="md:w-44 shrink-0">
          <nav class="settings-nav">
            {#each settingsGroups as group (group.title)}
              <p class="settings-nav-title">{group.title}</p>
              {#each group.items as item (item.href)}
                <a
                  href={item.href}
                  class="settings-nav-link"
                  class:settings-nav-link--active={item.isActive}
                  class:settings-nav-link--danger={item.danger}
                >
                  <wa-icon name={item.icon} class="text-sm opacity-70"></wa-icon>
                  {item.label}
                </a>
              {/each}
            {/each}
          </nav>
        </aside>
        <div class="flex-1 min-w-0 max-w-3xl">
          {#key pathname}
            <slot />
          {/key}
        </div>
      </div>
    {:else}
      {#key pathname}
        <slot />
      {/key}
    {/if}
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

  .settings-nav {
    display: flex;
    flex-direction: column;
    gap: 0.125rem;
  }

  .settings-nav-title {
    font-size: 0.7rem;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    color: rgb(255 255 255 / 0.35);
    padding: 1rem 0.75rem 0.375rem;
  }

  .settings-nav-title:first-child {
    padding-top: 0;
  }

  .settings-nav-link {
    display: flex;
    align-items: center;
    gap: 0.625rem;
    padding: 0.4rem 0.75rem;
    border-radius: 0.5rem;
    font-size: 0.875rem;
    color: rgb(255 255 255 / 0.65);
    transition: background-color 150ms;
  }

  .settings-nav-link:hover {
    color: #fff;
    background: rgb(255 255 255 / 0.05);
  }

  .settings-nav-link--active {
    color: #fff;
    background: rgb(255 255 255 / 0.1);
  }

  .settings-nav-link--danger {
    color: rgb(248 113 113 / 0.8);
  }

  .settings-nav-link--danger:hover,
  .settings-nav-link--danger.settings-nav-link--active {
    color: rgb(248 113 113);
    background: rgb(248 113 113 / 0.1);
  }

  @media (max-width: 767px) {
    .settings-nav {
      flex-direction: row;
      overflow-x: auto;
      scrollbar-width: none;
    }

    .settings-nav-title {
      display: none;
    }

    .settings-nav-link {
      white-space: nowrap;
    }
  }
</style>
