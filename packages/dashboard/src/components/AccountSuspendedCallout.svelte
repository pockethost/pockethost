<script lang="ts">
  import { userStore } from '$util/stores'

  /**
   * Account-level notice: shown on every logged-in dashboard page while the account is suspended. The suspension text
   * is the reason (the same text the account's instances answer with); support lifts it by hand.
   */

  $: suspension = ($userStore?.suspension ?? '').trim()
</script>

{#if suspension}
  <wa-callout variant="warning" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="account-suspended">
    <wa-icon slot="icon" name="envelope"></wa-icon>
    <div class="text-start flex flex-col gap-2">
      <strong>{suspension}</strong>
      <div>
        Your instances are paused until we sort this out. Please contact support at
        <a href="mailto:ben@pockethost.io" class="underline">ben@pockethost.io</a>
        or on
        <a href="https://discord.gg/nVTxCMEcGT" class="underline" target="_blank" rel="noopener">Discord</a>
        and we'll get it fixed.
      </div>
    </div>
  </wa-callout>
{/if}
