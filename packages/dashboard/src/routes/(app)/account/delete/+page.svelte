<script lang="ts">
  import { goto } from '$app/navigation'
  import FeatureTab from '$components/FeatureTab.svelte'
  import { client } from '$src/pocketbase-client'
  import { globalInstancesStore, globalInstancesStoreReady, userStore } from '$util/stores'
  import { ClientResponseError } from '@pockethost/server/common'

  $: instances = Object.values($globalInstancesStore).sort((a, b) => a.subdomain.localeCompare(b.subdomain))
  $: blocked = !$globalInstancesStoreReady || instances.length > 0

  let email = ''
  let password = ''
  let isSubmitting = false
  let errorMessage = ''

  $: canSubmit = !blocked && !isSubmitting && email.trim().length > 0 && password.length > 0

  const handleSubmit = async (e: Event) => {
    e.preventDefault()
    if (!canSubmit) return
    if (!confirm('Delete your PocketHost account now? This cannot be undone.')) return

    isSubmitting = true
    errorMessage = ''
    try {
      await client().client.send('/api/user/delete', { method: 'POST', body: { email: email.trim(), password } })
      client().logOut()
      goto('/')
    } catch (err) {
      errorMessage =
        err instanceof ClientResponseError
          ? err.response?.message || err.message
          : err instanceof Error
            ? err.message
            : 'Delete failed.'
    } finally {
      isSubmitting = false
    }
  }
</script>

<svelte:head>
  <title>Delete Account - PocketHost</title>
</svelte:head>

<FeatureTab title="Delete account" {errorMessage}>
  <svelte:fragment slot="summary">
    <p>Deleting your account is immediate and permanent.</p>
  </svelte:fragment>

  <wa-card class="wa-card-danger">
    <div class="wa-card-body wa-card-body--lg wa-stack-lg">
      {#if !$globalInstancesStoreReady}
        <p class="text-sm text-white/60">Loading your instances…</p>
      {:else if instances.length > 0}
        <div>
          <p class="text-sm text-white mb-3">
            Delete your instances first. This account still has {instances.length}
            {instances.length === 1 ? 'instance' : 'instances'}:
          </p>
          <ul class="space-y-2">
            {#each instances as inst (inst.id)}
              <li class="rounded-lg bg-white/5 border border-white/5 px-4 py-3 text-sm text-white">
                <span class="font-medium">{inst.subdomain}</span>
                <span class="mx-2 text-white/30">·</span>
                <a href="/instances/{inst.id}/delete" class="account-stat-link">Delete instance</a>
              </li>
            {/each}
          </ul>
          <p class="text-sm text-white/50 mt-3">
            Before you delete an instance, download a backup from its PocketBase admin (Settings → Backups) if you want
            to keep its data.
          </p>
        </div>
      {/if}

      <div>
        <p class="text-xs font-medium uppercase tracking-wide text-white/50 mb-3">What happens</p>
        <ul class="list-disc pl-5 space-y-1 text-sm text-white/80">
          <li>Your account, API tokens and SSH keys are deleted.</li>
          <li>An active subscription is cancelled now. The rest of the paid period is not refunded.</li>
          <li>A lifetime plan ends with the account.</li>
        </ul>
      </div>

      <form class="max-w-md pt-2 border-t border-white/10" onsubmit={handleSubmit}>
        <div class="auth-field-group mb-4">
          <label class="auth-label" for="deleteEmail">Your account email ({$userStore?.email})</label>
          <wa-input
            type="email"
            id="deleteEmail"
            value={email}
            oninput={(e: Event) => (email = (e.currentTarget as HTMLInputElement).value)}
            disabled={blocked}
            autocomplete="off"
            class="w-full"
          ></wa-input>
        </div>
        <div class="auth-field-group mb-4">
          <label class="auth-label" for="deletePassword">Password</label>
          <wa-input
            type="password"
            id="deletePassword"
            value={password}
            oninput={(e: Event) => (password = (e.currentTarget as HTMLInputElement).value)}
            disabled={blocked}
            autocomplete="current-password"
            class="w-full"
          ></wa-input>
          <a href="/login/password-reset" class="account-stat-link text-sm">Forgot your password?</a>
        </div>

        {#if !blocked}
          <p class="text-sm text-white/60">
            Enter your account email and password to turn on the Delete account button.
          </p>
        {/if}

        <div class="flex items-center gap-4 mt-6">
          <wa-button type="submit" variant="danger" disabled={!canSubmit} loading={isSubmitting}>
            <wa-icon slot="start" name="trash"></wa-icon>
            Delete account
          </wa-button>
          <a href="/account" class="account-stat-link text-sm">Cancel</a>
        </div>
      </form>
    </div>
  </wa-card>
</FeatureTab>
