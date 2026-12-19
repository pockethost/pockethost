<script lang="ts">
  import { hackerOffer, startHackerOffer } from '$util/billing'
  import { userStore } from '$util/stores'

  /**
   * Account-level notice for accounts still on the free Hacker plan, which retires February 6, 2027. Until the end of
   * that day, accounts that qualify (the mothership decides) also see the $99 lifetime offer. Never the SiteBanner,
   * which is reserved for PocketCon. Nothing shows until the offer is switched on (its coupon set on the mothership),
   * so the dashboard can ship before the announcement; after February 6 every Hacker account sees the retirement line.
   */

  let hacker = false
  let eligible = false
  let ended = false
  let checkedFor = ''
  let starting = false
  let errorMessage = ''

  $: if ($userStore?.id && $userStore.id !== checkedFor) {
    checkedFor = $userStore.id
    eligible = false
    hacker = $userStore.subscription === 'free' && ($userStore.subscription_quantity ?? 0) > 0
    if (hacker) {
      hackerOffer()
        .then((o) => {
          eligible = o.eligible
          ended = Date.now() >= new Date(o.endsAt).getTime()
        })
        .catch(() => (eligible = false))
    }
  }

  const start = async () => {
    if (starting) return
    starting = true
    errorMessage = ''
    try {
      await startHackerOffer()
    } catch (err) {
      errorMessage = err instanceof Error ? err.message : `Could not start checkout`
      starting = false
    }
  }
</script>

{#if hacker && (eligible || ended)}
  <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="hacker-offer">
    <wa-icon slot="icon" name="triangle-exclamation"></wa-icon>
    <div class="flex flex-col md:flex-row justify-between gap-4 w-full items-center">
      <div class="text-start flex flex-col gap-2">
        <div>
          <strong>The free Hacker plan retires February 6, 2027.</strong>
          {#if eligible}
            Until February 6, Hacker accounts can get a $99 lifetime plan: your instance forever, plus 5 bonus
            instances.
          {/if}
          <a href="/blog/hacker-plan-retiring" class="text-primary hover:underline">Details</a>
        </div>
        {#if errorMessage}<div class="text-sm text-red-400">{errorMessage}</div>{/if}
      </div>
      {#if eligible}
        <wa-button variant="brand" loading={starting} on:click={start}>Get lifetime for $99</wa-button>
      {/if}
    </div>
  </wa-callout>
{/if}
