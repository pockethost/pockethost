<script lang="ts">
  import { goto } from '$app/navigation'
  import { page } from '$app/stores'
  import RegionSelect from '$components/RegionSelect.svelte'
  import { INSTANCE_BARE_HOST, PUBLIC_HTTP_PROTOCOL } from '$lib/appEnv'
  import { client } from '$src/pocketbase-client'
  import { isInstanceFullyOff } from '$util/instancePower'
  import { freeCopyName, nameProblem } from '$util/instanceName'
  import { edgeRegionMap, isOnDockerServer, selectableRegions } from '$util/regions'
  import {
    globalInstancesStore,
    globalInstancesStoreReady,
    patchGlobalInstance,
    upsertGlobalInstance,
  } from '$util/stores'
  import type { InstanceFields, InstanceId } from '@pockethost/server/common'
  import { onDestroy } from 'svelte'

  /**
   * Choose a region for an instance on sfo-2 (the Docker server), step by step: name the copy, power the original off,
   * copy it into the region, power both on, check both answer /api/health, then open the copy. The copy's id is kept in
   * the URL (?copy=), so a reload picks up where it was.
   */

  const { duplicateInstance, getDuplicateOptions, updateInstance } = client()
  const regionMap = edgeRegionMap()
  const regions = selectableRegions()

  $: id = $page.params.instanceId as InstanceId
  $: original = $globalInstancesStore[id] as InstanceFields | undefined
  let copyId = ($page.url.searchParams.get('copy') ?? '') as InstanceId | ''
  $: copy = copyId ? ($globalInstancesStore[copyId] as InstanceFields | undefined) : undefined
  $: onDocker = !!original && isOnDockerServer($regionMap, original.edge) === true

  // Step 1: region and name
  let region = ''
  let room: Record<string, boolean> | undefined
  let roomFor = ''
  $: if (original && onDocker && roomFor !== original.id) {
    roomFor = original.id
    getDuplicateOptions(original.id)
      .then((o) => (room = o.regions))
      .catch(() => (room = undefined))
  }
  $: noRoom = !!region && room?.[region] === false

  let name = ''
  let touched = false
  let suggestedFor = ''
  $: if (original && suggestedFor !== original.subdomain) {
    suggestedFor = original.subdomain
    freeCopyName(original.subdomain).then((n) => {
      if (n && !touched) name = n
    })
  }
  /** Why the name can't be used ('' when it's free); undefined while it's being checked. */
  let nameError: string | undefined
  let checkedName = ''
  $: if (name && checkedName !== name) {
    const n = name
    checkedName = n
    nameError = undefined
    nameProblem(n.trim().toLowerCase()).then((problem) => {
      if (checkedName === n) nameError = problem
    })
  }
  let chosen = false
  $: nameDone = chosen || !!copyId

  // Step 2: power the original off
  $: originalOff = !!original && isInstanceFullyOff(original)
  $: offDone = !!copyId || (nameDone && originalOff)

  // Step 3: copy
  $: copyDone = copy?.duplicateStatus === 'ready'
  $: copyFailed = copy?.duplicateStatus === 'failed'

  // Step 4: power both on
  $: onDone = copyDone && !!original?.power && !!copy?.power

  // Step 5: health
  type Health = 'checking' | 'ok' | 'failed'
  let health: Record<string, Health> = {}
  $: healthDone = onDone && !!original && !!copy && health[original.id] === 'ok' && health[copy.id] === 'ok'

  $: step = !nameDone ? 1 : !offDone ? 2 : !copyDone ? 3 : !onDone ? 4 : !healthDone ? 5 : 6

  let busy = false
  let error = ''

  const run = async (f: () => Promise<unknown>) => {
    busy = true
    error = ''
    try {
      await f()
    } catch (e) {
      error = client()
        .parseError(e as Error)
        .join('\n')
    } finally {
      busy = false
    }
  }

  const setPower = async (instance: InstanceFields, power: boolean) => {
    if (instance.power === power) return
    patchGlobalInstance(instance.id, { power })
    try {
      await updateInstance({ id: instance.id, fields: { power } })
    } catch (e) {
      patchGlobalInstance(instance.id, { power: !power })
      throw e
    }
  }

  const choose = (e: Event) => {
    e.preventDefault()
    if (!region || noRoom || nameError !== '') return
    name = name.trim().toLowerCase()
    chosen = true
  }

  const powerOff = () => run(() => setPower(original!, false))

  const makeCopy = () =>
    run(async () => {
      const { instance: created } = await duplicateInstance(original!.id, name, region)
      upsertGlobalInstance(created)
      copyId = created.id
      const url = new URL($page.url)
      url.searchParams.set('copy', created.id)
      await goto(url, { replaceState: true, noScroll: true, keepFocus: true })
    })

  const powerOn = () =>
    run(async () => {
      await setPower(original!, true)
      await setPower(copy!, true)
    })

  // An instance starts on its first request, so each check retries for up to two minutes.
  let destroyed = false
  onDestroy(() => (destroyed = true))
  const healthUrl = (i: InstanceFields) => `${PUBLIC_HTTP_PROTOCOL}//${INSTANCE_BARE_HOST(i)}/api/health`
  const check = async (i: InstanceFields) => {
    health = { ...health, [i.id]: 'checking' }
    const until = Date.now() + 120_000
    while (!destroyed && Date.now() < until) {
      try {
        const res = await fetch(healthUrl(i), { cache: 'no-store', signal: AbortSignal.timeout(15_000) })
        if (res.ok) {
          health = { ...health, [i.id]: 'ok' }
          return
        }
      } catch {
        // not up yet
      }
      await new Promise((r) => setTimeout(r, 3000))
    }
    health = { ...health, [i.id]: 'failed' }
  }
  let checkStarted = false
  $: if (step === 5 && !checkStarted && original && copy) {
    checkStarted = true
    void check(original)
    void check(copy)
  }
  const recheck = () => {
    for (const i of [original, copy]) if (i && health[i.id] === 'failed') void check(i)
  }

  const steps = [
    'Choose a region and a name for the copy',
    'Power off the original',
    'Copy it into the new region',
    'Power both on',
    'Check that both answer',
  ]
  const healthLabel: Record<Health, string> = { checking: 'Checking…', ok: 'Healthy', failed: 'Not answering' }
</script>

<div class="max-w-2xl mx-auto pb-16">
  <a href="/dashboard" class="text-sm text-white/50 hover:text-white">← Dashboard</a>

  {#if !original}
    <p class="mt-6 text-white/70">{$globalInstancesStoreReady ? "This instance wasn't found." : 'Loading…'}</p>
  {:else}
    <h1 class="text-2xl font-semibold mt-4">Choose a region for {original.subdomain}</h1>
    <p class="text-sm text-white/70 mt-2">
      {original.subdomain} is on our sfo-2 server, which takes no new instances. These steps copy it into the region you choose,
      on the latest PocketBase. The original stays as it is until you delete it.
    </p>

    {#if !onDocker && !copyId}
      <p class="mt-6 text-white/70">
        This instance already runs in a region. <a href="/instances/{original.id}" class="text-primary hover:underline"
          >Open it</a
        >.
      </p>
    {:else}
      <ol class="mt-6 flex flex-col gap-3">
        {#each steps as label, i (label)}
          {@const n = i + 1}
          <li
            class="rounded-xl border p-4 {n === step
              ? 'border-white/25 bg-black/40'
              : 'border-white/10 bg-black/20'} {n > step ? 'opacity-50' : ''}"
          >
            <div class="flex items-center gap-3">
              <span
                class="flex items-center justify-center w-6 h-6 rounded-full text-xs font-semibold shrink-0 {n < step
                  ? 'bg-primary text-black'
                  : 'bg-white/10'}"
              >
                {#if n < step}<wa-icon name="check"></wa-icon>{:else}{n}{/if}
              </span>
              <span class="font-semibold">{label}</span>
            </div>

            {#if n === 1 && n < step}
              <p class="text-sm text-white/60 mt-2 ml-9">
                {copy?.subdomain ?? name} in {copy
                  ? (copy.edge && $regionMap[copy.edge]?.name) || 'its new region'
                  : ($regions ?? []).find((r) => r.id === region)?.name || region}
              </p>
            {/if}

            {#if n === step}
              <div class="mt-3 ml-9 flex flex-col gap-3">
                {#if n === 1}
                  <form class="flex flex-col gap-3" onsubmit={choose}>
                    <RegionSelect bind:value={region} />
                    {#if noRoom}
                      <p class="text-sm text-warning">
                        There isn't enough disk space in this region for a copy of this instance right now. Please
                        <a href="/support" class="text-primary hover:underline">contact support</a>.
                      </p>
                    {/if}
                    <label class="text-xs font-semibold uppercase tracking-wider text-white/50" for="move-name"
                      >Name of the copy</label
                    >
                    <wa-input
                      id="move-name"
                      type="text"
                      value={name}
                      oninput={(e: Event) => {
                        touched = true
                        name = (e.currentTarget as HTMLInputElement).value
                      }}
                    ></wa-input>
                    {#if name && nameError}
                      <p class="text-sm text-warning">{nameError}</p>
                    {/if}
                    <wa-button type="submit" variant="brand" disabled={!region || noRoom || nameError !== ''}
                      >Next</wa-button
                    >
                  </form>
                {:else if n === 2}
                  {#if original.power}
                    <p class="text-sm text-white/70">
                      {original.subdomain} has to be off while it's copied. It stops answering requests until you power it
                      on again in step 4.
                    </p>
                    <wa-button variant="brand" loading={busy} disabled={busy} onclick={powerOff}
                      >Power off {original.subdomain}</wa-button
                    >
                  {:else}
                    <p class="text-sm text-white/70">Waiting for {original.subdomain} to stop…</p>
                  {/if}
                {:else if n === 3}
                  {#if !copyId}
                    <p class="text-sm text-white/70">
                      Makes {name} in {region} with a copy of {original.subdomain}'s data, files and settings.
                    </p>
                    <wa-button variant="brand" loading={busy} disabled={busy} onclick={makeCopy}
                      >Make the copy</wa-button
                    >
                  {:else if copyFailed}
                    <p class="text-sm text-warning">The copy failed: {copy?.duplicateError}</p>
                    <p class="text-sm text-white/70">
                      {original.subdomain} wasn't changed. Delete {copy?.subdomain} from its Delete tab and start again, or
                      <a href="/support" class="text-primary hover:underline">contact support</a>.
                    </p>
                  {:else}
                    <p class="text-sm text-white/70">
                      Copying into {copy?.subdomain ?? 'the copy'}… Large instances can take a few minutes. You can
                      leave this page and come back.
                    </p>
                  {/if}
                {:else if n === 4}
                  <p class="text-sm text-white/70">
                    Turns {original.subdomain} back on (unchanged, still on sfo-2) and {copy?.subdomain} (in its new region).
                  </p>
                  <wa-button variant="brand" loading={busy} disabled={busy} onclick={powerOn}>Power both on</wa-button>
                {:else if n === 5}
                  {#each [original, copy] as i (i?.id)}
                    {#if i}
                      <p class="text-sm">
                        <span class="text-white/70">{i.subdomain}</span>
                        <span
                          class={health[i.id] === 'ok'
                            ? 'text-green-500'
                            : health[i.id] === 'failed'
                              ? 'text-warning'
                              : 'text-white/50'}>{healthLabel[health[i.id] ?? 'checking']}</span
                        >
                      </p>
                    {/if}
                  {/each}
                  {#if Object.values(health).includes('failed')}
                    <p class="text-sm text-white/70">
                      Check its Logs tab, then try again. If it still doesn't answer,
                      <a href="/support" class="text-primary hover:underline">contact support</a>.
                    </p>
                    <wa-button variant="neutral" onclick={recheck}>Check again</wa-button>
                  {/if}
                {/if}
                {#if error}
                  <p class="text-sm text-warning">{error}</p>
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      </ol>

      {#if step === 6 && copy}
        <div class="mt-6 flex flex-col gap-3">
          <p class="text-sm text-white/70">
            Both instances are running. {copy.subdomain} is the copy in its new region.
          </p>
          <wa-button variant="brand" href="/instances/{copy.id}">Go to {copy.subdomain}</wa-button>
        </div>
      {/if}
    {/if}
  {/if}
</div>
