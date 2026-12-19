<script lang="ts">
  import { goto } from '$app/navigation'
  import FeatureTab from '$components/FeatureTab.svelte'
  import RegionSelect from '$components/RegionSelect.svelte'
  import { client } from '$src/pocketbase-client'
  import { upsertGlobalInstance } from '$util/stores'
  import { isInstanceFullyOff } from '$util/instancePower'
  import { powerOffAndWait } from '$util/powerOff'
  import { edgeRegionMap, isOnDockerServer } from '$util/regions'
  import { freeCopyName, nameProblem } from '$util/instanceName'
  import { instance } from '../store'

  const { duplicateInstance, getDuplicateOptions } = client()

  // an instance on sfo-2 (the Docker server) can only be copied into another region: that's how it moves
  const regionMap = edgeRegionMap()
  $: onDocker = isOnDockerServer($regionMap, $instance.edge) === true
  let region = ''
  /** Per region, whether it has room for a copy of this instance; undefined until loaded. */
  let room: Record<string, boolean> | undefined
  let roomFor = ''
  $: if (onDocker && id && roomFor !== id) {
    roomFor = id
    getDuplicateOptions(id)
      .then((o) => (room = o.regions))
      .catch(() => (room = undefined))
  }
  $: noRoom = onDocker && !!region && room?.[region] === false

  $: ({ subdomain, id } = $instance)
  $: isFullyOff = isInstanceFullyOff($instance)
  $: isUnfinishedCopy = $instance.duplicateStatus === 'copying' || $instance.duplicateStatus === 'failed'

  let formSubdomain = ''
  let touched = false

  // suggest the first free name of <name>-copy, <name>-copy-2, <name>-copy-3...
  let suggestedFor = ''
  $: if (subdomain && suggestedFor !== subdomain) {
    suggestedFor = subdomain
    freeCopyName(subdomain).then((name) => {
      if (name && !touched) formSubdomain = name
    })
  }

  /** Why the name in the field can't be used ('' when it's free); undefined while it's being checked. */
  let nameError: string | undefined
  let checkedName = ''
  $: if (formSubdomain && checkedName !== formSubdomain) {
    const name = formSubdomain
    checkedName = name
    nameError = undefined
    nameProblem(name.trim().toLowerCase()).then((problem) => {
      if (checkedName === name) nameError = problem
    })
  }
  $: nameFree = nameError === ''

  let isBusy = false
  let errorMessage = ''

  const onDuplicate = async (e: Event) => {
    e.preventDefault()
    if (isUnfinishedCopy || isBusy || noRoom || !nameFree || (onDocker && !region)) return

    errorMessage = ''
    const name = formSubdomain.trim().toLowerCase()
    const where = onDocker ? ` in ${region}` : ''
    const off = isFullyOff ? '' : ` ${subdomain} will be powered off first and stay off.`
    if (!confirm(`Make a copy of ${subdomain} named ${name}${where}?${off}`)) return

    isBusy = true
    try {
      await powerOffAndWait($instance)
      const { instance: copy } = await duplicateInstance(id, name, onDocker ? region : undefined)
      upsertGlobalInstance(copy)
      await goto(`/instances/${copy.id}`)
    } catch (error) {
      errorMessage = client()
        .parseError(error as Error)
        .join('\n')
    } finally {
      isBusy = false
    }
  }
</script>

<FeatureTab title="Duplicate Instance" documentation="/docs/duplicate-instance" {errorMessage}>
  <svelte:fragment slot="summary">
    <p>
      Make a new instance with a copy of this one's data, files and settings. The copy starts on the newest PocketBase,
      so you can try an upgrade without touching this instance.
    </p>
    {#if !isFullyOff}
      <p class="mt-2">
        This instance is running. Duplicating powers it off first, so the copy is consistent. Power it back on once the
        copy is ready.
      </p>
    {/if}
    <p class="mt-2">
      The copy counts as one of your instances. If it works, rename the two to switch their names. If it doesn't, delete
      the copy and try again.
    </p>
    {#if onDocker}
      <p class="mt-2">
        This instance doesn't have a region yet. Choose a region for the copy: this is how it moves into one.
      </p>
    {/if}
  </svelte:fragment>

  {#if isUnfinishedCopy}
    <p class="text-sm text-white/70">This instance is a copy that isn't ready, so it can't be duplicated.</p>
  {:else}
    {#if onDocker}
      <div class="field mb-4">
        <span class="field-label">Region of the copy</span>
        <RegionSelect bind:value={region} disabled={isBusy} />
        {#if noRoom}
          <p class="text-sm text-warning">
            There isn't enough disk space in this region for a copy of this instance right now. Please
            <a href="/support" class="text-primary hover:underline">contact support</a>.
          </p>
        {/if}
      </div>
    {/if}
    <form class="flex duplicate-instance-form-container-query gap-4" onsubmit={onDuplicate}>
      <div class="field flex-1">
        <label class="field-label" for="duplicate-subdomain">Name of the copy</label>
        <wa-input
          id="duplicate-subdomain"
          type="text"
          value={formSubdomain}
          oninput={(e: Event) => {
            touched = true
            formSubdomain = (e.currentTarget as HTMLInputElement).value
          }}
          class="w-full"
          disabled={isBusy}
        ></wa-input>
        {#if formSubdomain && nameError}
          <p class="text-sm text-warning">{nameError}</p>
        {/if}
      </div>

      <wa-button
        type="submit"
        variant="brand"
        disabled={isBusy || noRoom || !nameFree || (onDocker && !region)}
        loading={isBusy}>{isFullyOff ? 'Duplicate Instance' : 'Power Off and Duplicate'}</wa-button
      >
    </form>
  {/if}
</FeatureTab>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .field-label {
    font-size: 0.75rem;
    font-weight: 600;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: rgb(255 255 255 / 0.5);
  }

  .duplicate-instance-form-container-query {
    flex-direction: column;
  }

  @container (min-width: 400px) {
    .duplicate-instance-form-container-query {
      flex-direction: row;
    }
  }
</style>
