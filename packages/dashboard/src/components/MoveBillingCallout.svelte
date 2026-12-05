<script lang="ts">
  import { page } from '$app/stores'
  import AcceptedPaymentMethods from '$components/AcceptedPaymentMethods.svelte'
  import { MOVE_BILLING_PATH, movableSubscriptions } from '$util/billing'
  import { userStore } from '$util/stores'

  /**
   * Account-level notice: shown on every logged-in dashboard page while the user pays Lemon Squeezy by PayPal. PayPal
   * subscriptions can't move to Stripe by themselves. Customer copy says only that PocketHost no longer accepts
   * PayPal.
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
      <div class="text-start flex flex-col gap-2">
        <div>
          <strong>PocketHost is no longer accepting PayPal payments.</strong>
          Please update your billing method before March 31, 2027. We accept:
        </div>
        <AcceptedPaymentMethods />
      </div>
      <wa-button href={MOVE_BILLING_PATH} variant="brand">Update billing method</wa-button>
    </div>
  </wa-callout>
{/if}
