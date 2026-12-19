<script lang="ts">
  import AlertBar from '$components/AlertBar.svelte'
  import { client } from '$src/pocketbase-client'
  import { instance } from './store'
  import Toggle from './Toggle.svelte'

  const { updateInstance, getSyncLogin } = client()

  $: ({ id, dev, autoVacuum } = $instance)

  // Admin Sync lives on the instance's owner row (instance_owners.sync_login), not on the instance
  let syncAdmin = false
  let loadedFor = ''
  $: if (id && id !== loadedFor) {
    loadedFor = id
    getSyncLogin(id).then((v) => {
      if (loadedFor === id) syncAdmin = v
    })
  }

  let errorMessage = ''

  const save = (fields: Record<string, boolean>, after?: () => void) => {
    errorMessage = ''
    updateInstance({ id, fields })
      .then(() => after?.())
      .catch((error) => {
        errorMessage = error.data?.message || error.message
      })
  }
</script>

<header class="dashboard-page-header">
  <h2 class="dashboard-page-title">Options</h2>
</header>

{#if errorMessage}
  <div class="mb-4"><AlertBar message={errorMessage} type="error" /></div>
{/if}

<div class="options-card">
  <div class="options-row">
    <div class="min-w-0">
      <p class="options-label">Dev mode <a href="/docs/dev-mode" target="_blank" class="options-docs">Docs</a></p>
      <p class="options-text">
        Shows debugging output in the instance logs (PocketBase v0.20.1 and later). The instance runs slower while it is
        on.
      </p>
    </div>
    <Toggle checked={!!dev} onClass="warning" onChange={(on) => save({ dev: on })} />
  </div>

  <div class="options-row">
    <div class="min-w-0">
      <p class="options-label">Admin sync <a href="/docs/admin-sync" target="_blank" class="options-docs">Docs</a></p>
      <p class="options-text">
        Keeps a superuser on the instance with the same login as your PocketHost account. If the control plane is
        briefly unavailable when the instance starts, the sync is skipped for that start; power off and on again to
        retry.
      </p>
    </div>
    <Toggle checked={!!syncAdmin} onChange={(on) => save({ syncAdmin: on }, () => (syncAdmin = on))} />
  </div>

  <div class="options-row">
    <div class="min-w-0">
      <p class="options-label">Auto vacuum <a href="/docs/auto-vacuum" target="_blank" class="options-docs">Docs</a></p>
      <p class="options-text">
        Reclaims disk space from the instance's SQLite databases during nightly maintenance, only while the instance is
        idle. A request that wakes it during a vacuum can wait up to about 5 seconds.
      </p>
    </div>
    <Toggle checked={autoVacuum ?? true} onChange={(on) => save({ autoVacuum: on })} />
  </div>

  <p class="options-note">Changing Dev mode or Admin sync restarts a running instance.</p>
</div>

<style>
  .options-card {
    border-radius: 0.75rem;
    border: 1px solid rgb(255 255 255 / 0.1);
    background: rgb(17 17 17 / 0.8);
  }

  .options-row {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 1.5rem;
    padding: 1rem 1.25rem;
    border-bottom: 1px solid rgb(255 255 255 / 0.08);
  }

  .options-label {
    font-size: 0.875rem;
    font-weight: 600;
    color: #fff;
  }

  .options-docs {
    margin-left: 0.5rem;
    font-weight: 400;
    font-size: 0.75rem;
    color: rgb(255 255 255 / 0.45);
  }

  .options-docs:hover {
    color: #fff;
  }

  .options-text {
    margin-top: 0.25rem;
    font-size: 0.8125rem;
    line-height: 1.5;
    color: rgb(255 255 255 / 0.6);
  }

  .options-note {
    padding: 0.75rem 1.25rem;
    font-size: 0.75rem;
    color: rgb(255 255 255 / 0.45);
  }
</style>
