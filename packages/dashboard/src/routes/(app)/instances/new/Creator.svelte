<script lang="ts">
  import Card from '$components/cards/Card.svelte'
  import CardHeader from '$components/cards/CardHeader.svelte'
  import RegionSelect from '$components/RegionSelect.svelte'
  import { client } from '$src/pocketbase-client'
  import { handleCreateNewInstance } from '$util/database'
  import { writable } from 'svelte/store'
  import { slide } from 'svelte/transition'
  import { DEFAULT_REGION } from '$util/regionGroups'

  let region = $state(DEFAULT_REGION)

  const instanceNameField = writable('')
  const instanceInfo = writable({
    name: '',
    fetching: true,
    available: false,
  })

  const generateSlug = async () => {
    instanceInfo.update((info) => ({ ...info, fetching: true }))
    const { instanceName: name } = await client().client.send(`/api/signup`, {})
    instanceInfo.update((info) => ({
      ...info,
      available: true,
      name,
      fetching: false,
    }))
    instanceNameField.set(name)
  }

  instanceNameField.subscribe(async (name) => {
    if (name !== $instanceInfo.name) {
      try {
        instanceInfo.update((info) => ({
          ...info,
          fetching: true,
        }))

        await client().client.send(`/api/signup?name=${encodeURIComponent(name)}`, {})

        instanceInfo.update((info) => ({
          ...info,
          fetching: false,
          available: true,
          name,
        }))
      } catch (e) {
        instanceInfo.update((info) => ({
          ...info,
          fetching: false,
          available: false,
          name,
        }))
      }
    }
  })

  generateSlug()

  let formError = $state('')
  let isSubmitting = $state(false)

  let isFormButtonDisabled = $derived($instanceInfo.name.length === 0 || !$instanceInfo.available)

  const handleInstanceNameRegeneration = () => {
    generateSlug()
  }

  const handleSubmit = async (e: SubmitEvent) => {
    e.preventDefault()

    isSubmitting = true
    formError = ''

    await handleCreateNewInstance($instanceNameField, region, (error) => {
      formError = error
    }).finally(async () => {
      isSubmitting = false
    })
  }
</script>

<Card>
  <form class="wa-card-body" onsubmit={handleSubmit}>
    <CardHeader>Choose a name for your PocketBase instance.</CardHeader>

    <div class="flex rename-instance-form-container-query gap-2">
      <div class="min-w-0 flex-1">
        <wa-input
          type="text"
          value={$instanceNameField}
          oninput={(e: Event) => instanceNameField.set((e.currentTarget as HTMLInputElement).value)}
          class="w-full"
        ></wa-input>
      </div>

      <wa-button
        type="button"
        variant="neutral"
        appearance="outline"
        aria-label="Regenerate Instance Name"
        onclick={handleInstanceNameRegeneration}
      >
        <wa-icon name="rotate"></wa-icon>
      </wa-button>
    </div>

    <div style="font-size: 15px;" class="mb-4">
      {#if $instanceInfo.fetching}
        Verifying...
      {:else if $instanceInfo.available}
        <span class="text-success"> https://{$instanceInfo.name}.pockethost.io ✔︎</span>
      {:else}
        <span class="text-error"> https://{$instanceInfo.name}.pockethost.io ❌</span>
      {/if}
    </div>

    <div class="mb-5">
      <RegionSelect bind:value={region} />
    </div>

    {#if formError}
      <wa-callout variant="danger" class="mb-5">
        <wa-icon slot="icon" name="circle-exclamation"></wa-icon>
        <span>{formError}</span>
      </wa-callout>
    {/if}

    <div class="flex items-center justify-center gap-4">
      <wa-button href="/dashboard" variant="neutral" class="flex-1">Cancel</wa-button>

      <wa-button type="submit" variant="brand" class="flex-1" disabled={isFormButtonDisabled}>
        {#if isSubmitting}
          <span class="inline-block w-5 h-5 border-2 border-white/30 border-t-white rounded-full animate-spin"></span>
        {:else}
          Create
          <wa-icon slot="end" name="arrow-right"></wa-icon>
        {/if}
      </wa-button>
    </div>
  </form>
</Card>

<style>
  .rename-instance-form-container-query {
    flex-direction: column;
  }

  @container (min-width: 400px) {
    .rename-instance-form-container-query {
      flex-direction: row;
    }
  }
</style>
