<script lang="ts">
  import { page } from '$app/stores'
  import AcceptedPaymentMethods from '$components/AcceptedPaymentMethods.svelte'
  import FeatureTab from '$components/FeatureTab.svelte'
  import { movableSubscriptions, startMoveBilling, type MovableSubscription } from '$util/billing'
  import { userStore } from '$util/stores'

  /**
   * Move a Lemon Squeezy PayPal subscription to Stripe (Lemon Squeezy stops processing March 31, 2027). Each one checks
   * out once on Stripe for the same plan and quantity, free until its next renewal, and the PayPal subscription is
   * cancelled for them. Customer copy says only that PocketHost no longer accepts PayPal: no Lemon Squeezy, no Stripe
   * (a customer read "Lemon Squeezy is retiring" as PocketHost shutting down).
   */

  let subs: MovableSubscription[] | null = null
  let loadedFor = ''
  let errorMessage = ''
  let moving = ''

  $: moved = $page.url.searchParams.get('moved') === '1'
  $: if ($userStore?.id && $userStore.id !== loadedFor) {
    loadedFor = $userStore.id
    movableSubscriptions()
      .then((s) => (subs = s))
      .catch((err) => {
        subs = []
        errorMessage = err instanceof Error ? err.message : `Could not load your subscriptions`
      })
  }

  const formatDate = (value?: string) =>
    value ? new Date(value).toLocaleDateString(undefined, { year: 'numeric', month: 'long', day: 'numeric' }) : ''

  const instances = (n: number) => `${n} ${n === 1 ? 'instance' : 'instances'}`

  const move = async (item: string) => {
    if (moving) return
    moving = item
    errorMessage = ''
    try {
      await startMoveBilling(item)
    } catch (err) {
      errorMessage = err instanceof Error ? err.message : `Could not start the move`
      moving = ''
    }
  }
</script>

<svelte:head>
  <title>Update your billing method - PocketHost</title>
</svelte:head>

<FeatureTab title="Update your billing method" {errorMessage}>
  <svelte:fragment slot="summary">
    <p class="text-sm text-white/70 leading-relaxed">
      PocketHost is no longer accepting PayPal payments. Please update your billing method before March 31, 2027. We
      accept:
    </p>
    <div class="mt-3"><AcceptedPaymentMethods /></div>
  </svelte:fragment>

  {#if moved}
    <wa-callout variant="success" open class="mb-4">
      <wa-icon slot="icon" name="circle-check"></wa-icon>
      Thanks! Your billing method is updated. We've cancelled your PayPal subscription, so PayPal won't charge you again,
      and your instances keep running as they are. It can take a minute to show here.
      <p class="mt-3"><a href="/account" class="account-stat-link">Back to account</a></p>
    </wa-callout>
  {/if}

  {#if subs === null}
    <p class="text-sm text-white/70">Loading…</p>
  {:else if subs.length === 0}
    {#if !moved}
      <wa-callout variant="neutral" open>
        <wa-icon slot="icon" name="circle-info"></wa-icon>
        Nothing to update: this account has no subscription paid by PayPal.
        <a href="/account" class="account-stat-link">Back to account</a>
      </wa-callout>
    {/if}
  {:else}
    <div class="flex flex-col gap-4">
      {#each subs as sub (sub.item)}
        <div class="rounded-lg border border-white/10 bg-white/5 p-4 flex flex-col md:flex-row gap-4 md:items-center">
          <div class="flex-1 text-sm text-white/80 leading-relaxed">
            <div class="text-base font-semibold text-white">{sub.name || sub.sku}</div>
            <div>{instances(sub.quantity)}, paid by PayPal</div>
            {#if !sub.available}
              <div class="mt-1">
                This plan can't be updated here yet. Email
                <a href="mailto:support@pockethost.io" class="account-stat-link">support@pockethost.io</a> and we'll update
                it for you.
              </div>
            {:else if sub.firstChargeAt}
              <div class="mt-1">
                You pay nothing today. Your first charge is on {formatDate(sub.firstChargeAt)}, the day PayPal would have
                charged you.
              </div>
            {:else}
              <div class="mt-1">Your PayPal payment is behind, so you'll be charged when you check out.</div>
            {/if}
          </div>
          {#if sub.available}
            <wa-button variant="brand" loading={moving === sub.item} disabled={!!moving} onclick={() => move(sub.item)}>
              Update billing method
            </wa-button>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</FeatureTab>
