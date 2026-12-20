<script lang="ts">
  import { hackerLtd, startHackerLtd } from '$util/billing'
  import { userStore } from '$util/stores'

  /**
   * Account-level notice for Hacker LTD ($99, 6 instances) until March 1, 2027 (Pacific), shown only to accounts the
   * mothership says qualify: Hacker accounts (the free Hacker plan retires February 6, 2027) and accounts that paid
   * before. Nothing shows while Hacker LTD isn't on sale, so the dashboard can ship before the announcement. Never the
   * SiteBanner, which is reserved for PocketCon.
   */

  // the free Hacker plan retires at the end of February 6, 2027 Pacific
  const hackerRetired = () => Date.now() >= Date.UTC(2027, 1, 7, 8)

  let eligible = false
  let audience = ''
  let checkedFor = ''
  let starting = false
  let errorMessage = ''

  $: if ($userStore?.id && $userStore.id !== checkedFor) {
    checkedFor = $userStore.id
    eligible = false
    if ($userStore.subscription_status !== 'active') {
      hackerLtd()
        .then((o) => {
          eligible = o.eligible
          audience = o.audience ?? ''
        })
        .catch(() => (eligible = false))
    }
  }

  const start = async () => {
    if (starting) return
    starting = true
    errorMessage = ''
    try {
      await startHackerLtd()
    } catch (err) {
      errorMessage = err instanceof Error ? err.message : `Could not start checkout`
      starting = false
    }
  }
</script>

{#if eligible}
  <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="hacker-ltd">
    <wa-icon slot="icon" name={audience === 'comeback' ? 'gift' : 'triangle-exclamation'}></wa-icon>
    <div class="flex flex-col md:flex-row justify-between gap-4 w-full items-center">
      <div class="text-start flex flex-col gap-2">
        <div>
          {#if audience === 'comeback'}
            <strong>Welcome back.</strong>
            Until March 1, 2027, you can get Hacker LTD for $99: one instance forever, plus 5 bonus instances.
          {:else}
            <strong
              >{hackerRetired()
                ? 'The free Hacker plan retired on February 6, 2027.'
                : 'The free Hacker plan retires February 6, 2027.'}</strong
            >
            Until March 1, Hacker accounts can get Hacker LTD for $99: your instance forever, plus 5 bonus instances.
            <a href="/blog/hacker-plan-retiring" class="text-primary hover:underline">Details</a>
          {/if}
        </div>
        {#if errorMessage}<div class="text-sm text-red-400">{errorMessage}</div>{/if}
      </div>
      <wa-button variant="brand" loading={starting} on:click={start}>Get Hacker LTD for $99</wa-button>
    </div>
  </wa-callout>
{/if}
