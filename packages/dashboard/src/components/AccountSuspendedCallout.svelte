<script lang="ts">
  import { userStore } from '$util/stores'

  /**
   * Account-level notice: shown on every logged-in dashboard page while the account is suspended. The suspension text
   * is the whole message (the same text the account's instances answer with); support lifts it by hand.
   */

  $: suspension = ($userStore?.suspension ?? '').trim()
</script>

{#if suspension}
  <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="account-suspended">
    <wa-icon slot="icon" name="envelope"></wa-icon>
    <div class="text-start">{suspension}</div>
  </wa-callout>
{/if}
