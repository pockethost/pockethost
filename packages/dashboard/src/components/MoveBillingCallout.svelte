<script lang="ts">
  import { page } from '$app/stores'
  import { MOVE_BILLING_PATH, movableSubscriptions } from '$util/billing'
  import { userStore } from '$util/stores'

  /**
   * Account-level notice: shown on every logged-in dashboard page while the user pays Lemon Squeezy by PayPal. Lemon
   * Squeezy, our payment provider, is retiring; PayPal subscriptions can't move to Stripe by themselves.
   */

  let count = 0
  let checkedFor = ''
  // only Lemon Squeezy accounts can have one; ask once per signed-in user
  $: if ($userStore?.id && $userStore.id !== checkedFor) {
    checkedFor = $userStore.id
    count = 0
    if ($userStore.billing_provider === 'lemonsqueezy') {
      movableSubscriptions()
        .then((subs) => (count = subs.length))
        .catch(() => (count = 0))
    }
  }
  $: onPage = $page.url.pathname === MOVE_BILLING_PATH
</script>

{#if count > 0 && !onPage}
  <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="move-billing">
    <wa-icon slot="icon" name="credit-card"></wa-icon>
    <div class="flex flex-col md:flex-row justify-between gap-4 w-full items-center">
      <div class="text-start">
        <strong>Move your billing before March 31, 2027.</strong>
        Lemon Squeezy, our payment provider, is retiring, and we're moving your billing to Stripe. PayPal can't make the move,
        so please switch to a card, Apple Pay, Google Pay or Link. You won't pay anything until your next renewal.
      </div>
      <wa-button href={MOVE_BILLING_PATH} variant="brand" size="s">Move your billing</wa-button>
    </div>
  </wa-callout>
{/if}
