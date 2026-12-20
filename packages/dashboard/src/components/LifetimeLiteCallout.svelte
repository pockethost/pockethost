<script lang="ts">
  import { lifetimeLite, startLifetimeLite } from '$util/billing'
  import { userStore } from '$util/stores'

  /**
   * Account-level notice for Lifetime Lite ($99, 6 instances) until the end of February 6, 2027, for accounts the
   * mothership says qualify: Hacker accounts (the free Hacker plan retires that day) and accounts that paid before.
   * After February 6, Hacker accounts still see the retirement line. Never the SiteBanner, which is reserved for
   * PocketCon. Nothing shows while Lite isn't on sale, so the dashboard can ship before the announcement.
   */

  let hacker = false
  let eligible = false
  let audience = ''
  let ended = false
  let checkedFor = ''
  let starting = false
  let errorMessage = ''

  $: if ($userStore?.id && $userStore.id !== checkedFor) {
    checkedFor = $userStore.id
    eligible = false
    hacker = $userStore.subscription === 'free' && ($userStore.subscription_quantity ?? 0) > 0
    if ($userStore.subscription_status !== 'active') {
      lifetimeLite()
        .then((o) => {
          eligible = o.eligible
          audience = o.audience ?? ''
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
      await startLifetimeLite()
    } catch (err) {
      errorMessage = err instanceof Error ? err.message : `Could not start checkout`
      starting = false
    }
  }
</script>

{#if eligible || (hacker && ended)}
  <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="lifetime-lite">
    <wa-icon slot="icon" name={audience === 'comeback' ? 'gift' : 'triangle-exclamation'}></wa-icon>
    <div class="flex flex-col md:flex-row justify-between gap-4 w-full items-center">
      <div class="text-start flex flex-col gap-2">
        <div>
          {#if audience === 'comeback'}
            <strong>Welcome back.</strong>
            Until February 6, 2027, you can get Lifetime Lite for $99: one instance forever, plus 5 bonus instances.
          {:else}
            <strong>The free Hacker plan retires February 6, 2027.</strong>
            {#if eligible}
              Until February 6, Hacker accounts can get Lifetime Lite for $99: your instance forever, plus 5 bonus
              instances.
            {/if}
            <a href="/blog/hacker-plan-retiring" class="text-primary hover:underline">Details</a>
          {/if}
        </div>
        {#if errorMessage}<div class="text-sm text-red-400">{errorMessage}</div>{/if}
      </div>
      {#if eligible}
        <wa-button variant="brand" loading={starting} on:click={start}>Get Lifetime Lite for $99</wa-button>
      {/if}
    </div>
  </wa-callout>
{/if}
