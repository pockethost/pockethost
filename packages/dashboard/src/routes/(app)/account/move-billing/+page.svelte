<script lang="ts">
  import { page } from '$app/stores'
  import FeatureTab from '$components/FeatureTab.svelte'
  import { movableSubscriptions, startMoveBilling, type MovableSubscription } from '$util/billing'
  import { userStore } from '$util/stores'

  /**
   * Move a Lemon Squeezy PayPal subscription to Stripe. Lemon Squeezy, our payment provider, is retiring on March 31,
   * 2027; card subscriptions move to Stripe by themselves, PayPal ones can't. Each one checks out once on Stripe for
   * the same plan and quantity, free until its next renewal, and the PayPal subscription is cancelled for them.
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
  <title>Move your billing - PocketHost</title>
</svelte:head>

<FeatureTab title="Move your billing" {errorMessage}>
  <svelte:fragment slot="summary">
    <p class="text-sm text-white/70 leading-relaxed">
      Lemon Squeezy, our payment provider, is retiring, and we're moving your billing to Stripe. Subscriptions paid by
      card move by themselves. PayPal can't make the move, so a PayPal subscription needs one checkout on Stripe, with a
      card, Apple Pay, Google Pay or Link. Do it before March 31, 2027.
    </p>
  </svelte:fragment>

  {#if moved}
    <wa-callout variant="success" open class="mb-4">
      <wa-icon slot="icon" name="circle-check"></wa-icon>
      Thanks! Your billing is on Stripe now. We've cancelled your PayPal subscription, so PayPal won't charge you again, and
      your instances keep running as they are. It can take a minute to show here.
      <p class="mt-3"><a href="/account" class="account-stat-link">Back to account</a></p>
    </wa-callout>
  {/if}

  {#if subs === null}
    <p class="text-sm text-white/70">Loading…</p>
  {:else if subs.length === 0}
    {#if !moved}
      <wa-callout variant="neutral" open>
        <wa-icon slot="icon" name="circle-info"></wa-icon>
        Nothing to move: this account has no PayPal subscription through Lemon Squeezy.
        <a href="/account" class="account-stat-link">Back to account</a>
      </wa-callout>
    {/if}
  {:else}
    <div class="flex flex-col gap-4">
      {#each subs as sub (sub.item)}
        <div class="rounded-lg border border-white/10 bg-white/5 p-4 flex flex-col md:flex-row gap-4 md:items-center">
          <div class="flex-1 text-sm text-white/80 leading-relaxed">
            <div class="text-base font-semibold text-white">{sub.name || sub.product}</div>
            <div>{instances(sub.quantity)}, paid by PayPal</div>
            {#if !sub.available}
              <div class="mt-1">
                This plan can't move by itself yet. Email
                <a href="mailto:support@pockethost.io" class="account-stat-link">support@pockethost.io</a> and we'll move
                it for you.
              </div>
            {:else if sub.trialDays > 0}
              <div class="mt-1">
                You pay nothing today. Stripe charges you on {formatDate(sub.renewsAt)}, the day PayPal would have.
              </div>
            {:else}
              <div class="mt-1">Your PayPal payment is behind, so Stripe charges you when you check out.</div>
            {/if}
          </div>
          {#if sub.available}
            <wa-button variant="brand" loading={moving === sub.item} disabled={!!moving} onclick={() => move(sub.item)}>
              Move to Stripe
            </wa-button>
          {/if}
        </div>
      {/each}
    </div>
  {/if}
</FeatureTab>
