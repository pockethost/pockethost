<script lang="ts">
  import FeatureTab from '$components/FeatureTab.svelte'
  import { client } from '$src/pocketbase-client'
  import { instance } from '../store'
  import Toggle from '../Toggle.svelte'

  const { updateInstance } = client()

  $: ({ id, dev } = $instance)

  let errorMessage = ''

  const handleChange = (isChecked: boolean) => {
    updateInstance({ id, fields: { dev: isChecked } })
      .then(() => 'saved')
      .catch((error) => {
        errorMessage = error.data.message || error.message
      })
  }
</script>

<FeatureTab title="Dev Mode" documentation="/docs/dev-mode" {errorMessage}>
  <svelte:fragment slot="summary">
    <p>
      Starting with PocketBase v0.20.1, your instance will show debugging output in the instance logs. Performance is
      degraded while Dev Mode is active.
    </p>
    <p class="text-white/60 text-sm mt-2">If your instance is running, changing this restarts it.</p>
  </svelte:fragment>

  <wa-card class="border border-white/10 bg-[#111111]/80 shadow-lg overflow-hidden">
    <div class="wa-card-body wa-card-body--lg">
      <Toggle onChange={handleChange} checked={!!dev} onClass="warning" />
    </div>
  </wa-card>
</FeatureTab>
