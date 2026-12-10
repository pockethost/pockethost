<script lang="ts">
  import FeatureTab from '$components/FeatureTab.svelte'
  import { client } from '$src/pocketbase-client'
  import { DPA_COLLECTION, DPA_VERSION, type DpaAcceptance, type DpaRole } from '@pockethost/server/common'
  import { userStore } from '$util/stores'
  import { onMount } from 'svelte'

  let acceptances: DpaAcceptance[] = []
  let loading = true
  let saving = false
  let errorMessage = ''
  let successMessage = ''
  let legalName = ''
  let address = ''
  let country = ''
  let name = ''
  let title = ''
  let role: DpaRole | '' = ''
  let agreed = false

  // Only paid plans are offered the DPA; the server checks the same (dpaPaidAccount).
  $: paid =
    ['premium', 'founder', 'flounder'].includes($userStore?.subscription ?? '') &&
    ($userStore?.subscription_quantity ?? 0) > 0
  $: current = acceptances.find((a) => a.version === DPA_VERSION)
  $: filled = [legalName, address, country, name].every((v) => v.trim().length > 0) && role !== ''
  $: canAccept = !saving && agreed && filled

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
      // The server fills in the user, account email, IP and browser. The client sends the version, signer and customer.
      const row = await client().client.collection(DPA_COLLECTION).create<DpaAcceptance>({
        version: DPA_VERSION,
        legal_name: legalName.trim(),
        address: address.trim(),
        country: country.trim(),
        name: name.trim(),
        title: title.trim(),
        role,
      })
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

  const value = (e: Event) => (e.currentTarget as HTMLInputElement).value
</script>

<FeatureTab title="Data Processing Agreement" documentation="/docs/dpa" bind:errorMessage {successMessage} successFlash>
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
      {current.legal_name} accepted version {current.version} on {formatDate(current.created)}, signed by
      {current.name}{current.title ? `, ${current.title}` : ''} ({current.email}), as {current.role}. Keep a copy by
      printing or saving the
      <a href={`/dpa/v${current.version}`} class="account-stat-link">Data Processing Agreement</a> page.
    </wa-callout>
  {:else if !paid}
    <wa-callout variant="neutral" class="wa-callout-padded wa-callout-subtle-border max-w-form">
      <wa-icon slot="icon" name="file-signature"></wa-icon>
      The Data Processing Agreement is available on paid plans.
      <a href="/access" class="account-stat-link">Upgrade your plan</a> to accept it.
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
        <label class="auth-label" for="dpaLegalName">Customer's legal name</label>
        <wa-input
          id="dpaLegalName"
          value={legalName}
          oninput={(e: Event) => (legalName = value(e))}
          autocomplete="organization"
          class="w-full"
        ></wa-input>
        <p class="text-sm text-neutral-400 mt-2">
          Your company's registered name, or your own name if you accept for yourself.
        </p>
      </div>
      <div class="auth-field-group">
        <label class="auth-label" for="dpaAddress">Address</label>
        <wa-textarea
          id="dpaAddress"
          value={address}
          oninput={(e: Event) => (address = value(e))}
          autocomplete="street-address"
          rows="2"
          class="w-full"
        ></wa-textarea>
      </div>
      <div class="auth-field-group">
        <label class="auth-label" for="dpaCountry">Country</label>
        <wa-input
          id="dpaCountry"
          value={country}
          oninput={(e: Event) => (country = value(e))}
          autocomplete="country-name"
          class="w-full"
        ></wa-input>
      </div>
      <div class="auth-field-group">
        <label class="auth-label" for="dpaRole">Your role for the data in your instances</label>
        <wa-select
          id="dpaRole"
          value={role}
          oninput={(e: Event) => (role = value(e) as DpaRole)}
          placeholder="Choose one"
          class="w-full"
        >
          <wa-option value="controller">Controller: it's our own app and our users' data</wa-option>
          <wa-option value="processor">Processor: we build or run the app for a client</wa-option>
        </wa-select>
      </div>
      <div class="auth-field-group">
        <label class="auth-label" for="dpaName">Your full name</label>
        <wa-input id="dpaName" value={name} oninput={(e: Event) => (name = value(e))} autocomplete="name" class="w-full"
        ></wa-input>
      </div>
      <div class="auth-field-group">
        <label class="auth-label" for="dpaTitle">Your title (optional)</label>
        <wa-input
          id="dpaTitle"
          value={title}
          oninput={(e: Event) => (title = value(e))}
          autocomplete="organization-title"
          class="w-full"
        ></wa-input>
      </div>
      <wa-checkbox checked={agreed} onchange={(e: Event) => (agreed = (e.currentTarget as HTMLInputElement).checked)}>
        I have read the <a href={`/dpa/v${DPA_VERSION}`} target="_blank" class="account-stat-link"
          >Data Processing Agreement</a
        >
        (version
        {DPA_VERSION}) and accept it, including the EU Standard Contractual Clauses and UK Addendum it incorporates, on
        behalf of {legalName.trim() || 'the customer named above'}. I am authorized to bind it.
      </wa-checkbox>
      <div>
        <wa-button variant="brand" onclick={accept} disabled={!canAccept}>
          {saving ? 'Saving…' : 'Accept'}
        </wa-button>
      </div>
    </form>
  {/if}
</FeatureTab>
