<script lang="ts">
  import FeatureTab from '$components/FeatureTab.svelte'
  import { client } from '$src/pocketbase-client'
  import { DPA_COLLECTION, DPA_VERSION, type DpaAcceptance } from '@pockethost/server/common'
  import { onMount } from 'svelte'

  let acceptances: DpaAcceptance[] = []
  let loading = true
  let saving = false
  let errorMessage = ''
  let successMessage = ''
  let name = ''
  let company = ''
  let agreed = false

  $: current = acceptances.find((a) => a.version === DPA_VERSION)
  $: canAccept = !saving && agreed && name.trim().length > 0

  const load = async () => {
    loading = true
    errorMessage = ''
    try {
      acceptances = await client().client.collection(DPA_COLLECTION).getFullList<DpaAcceptance>({ sort: '-created' })
    } catch (error) {
      console.error('[dpa] load failed', error)
      errorMessage = 'Could not load your Data Processing Agreement status. Please reload the page.'
    } finally {
      loading = false
    }
  }

  onMount(load)

  const accept = async (e?: Event) => {
    e?.preventDefault()
    if (!canAccept) return
    saving = true
    errorMessage = ''
    successMessage = ''
    try {
      // The server fills in the user, account email, IP and browser. The client only names the version and signer.
      const row = await client()
        .client.collection(DPA_COLLECTION)
        .create<DpaAcceptance>({ version: DPA_VERSION, name: name.trim(), company: company.trim() })
      acceptances = [row, ...acceptances]
      successMessage = 'Thanks. You accepted the Data Processing Agreement.'
    } catch (error) {
      console.error('[dpa] accept failed', error)
      const message = client()
        .parseError(error as Error)
        .join(' ')
        .trim()
      errorMessage = message || 'Could not record your acceptance. Please try again.'
    } finally {
      saving = false
    }
  }

  const formatDate = (iso: string) =>
    new Date(iso.replace(' ', 'T')).toLocaleString(undefined, { dateStyle: 'long', timeStyle: 'short' })
</script>

<FeatureTab title="Data Processing Agreement" documentation="/dpa" bind:errorMessage {successMessage} successFlash>
  <svelte:fragment slot="summary">
    <p>
      If your app stores personal data of people in the EU, the UK or Switzerland, data protection law asks you to have
      a Data Processing Agreement (DPA) with your host. Ours covers the data in your instances and includes the EU
      Standard Contractual Clauses. Read the <a href="/dpa" class="account-stat-link">Data Processing Agreement</a> and
      the list of <a href="/sub-processors" class="account-stat-link">sub-processors</a>, then accept it here.
    </p>
  </svelte:fragment>

  {#if loading}
    <div class="flex items-center gap-3 text-white/60 py-8">
      <wa-icon name="spinner" class="animate-spin"></wa-icon>
      <span>Loading…</span>
    </div>
  {:else if current}
    <wa-callout variant="success" class="wa-callout-padded wa-callout-subtle-border max-w-form">
      <wa-icon slot="icon" name="file-signature"></wa-icon>
      Accepted version {current.version} on {formatDate(current.created)} by {current.name}{current.company
        ? ` for ${current.company}`
        : ''} ({current.email}). Keep a copy by printing or saving the
      <a href="/dpa" class="account-stat-link">Data Processing Agreement</a> page.
    </wa-callout>
  {:else}
    <form class="max-w-form space-y-4" onsubmit={accept} novalidate>
      {#if acceptances[0]}
        <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border">
          <wa-icon slot="icon" name="file-signature"></wa-icon>
          The Data Processing Agreement changed since you accepted version {acceptances[0]?.version}. Please read and
          accept version {DPA_VERSION}.
        </wa-callout>
      {/if}
      <div class="auth-field-group">
        <label class="auth-label" for="dpaName">Your full name</label>
        <wa-input
          id="dpaName"
          value={name}
          oninput={(e: Event) => (name = (e.currentTarget as HTMLInputElement).value)}
          autocomplete="name"
          class="w-full"
        ></wa-input>
      </div>
      <div class="auth-field-group">
        <label class="auth-label" for="dpaCompany">Company (optional)</label>
        <wa-input
          id="dpaCompany"
          value={company}
          oninput={(e: Event) => (company = (e.currentTarget as HTMLInputElement).value)}
          autocomplete="organization"
          class="w-full"
        ></wa-input>
        <p class="text-sm text-neutral-400 mt-2">Leave it empty if you accept for yourself.</p>
      </div>
      <wa-checkbox checked={agreed} onchange={(e: Event) => (agreed = (e.currentTarget as HTMLInputElement).checked)}>
        I have read the <a href="/dpa" target="_blank" class="account-stat-link">Data Processing Agreement</a>
        (version {DPA_VERSION}) and accept it{company.trim() ? ` on behalf of ${company.trim()}` : ''}. I am authorized
        to do so.
      </wa-checkbox>
      <div>
        <wa-button variant="brand" onclick={accept} disabled={!canAccept}>
          {saving ? 'Saving…' : 'Accept'}
        </wa-button>
      </div>
    </form>
  {/if}
</FeatureTab>
