<script lang="ts">
  import { userStore } from '$util/stores'

  /**
   * Account-level notice: shown on every logged-in dashboard page while the account is suspended. The suspension text
   * is the reason (the same text the account's instances answer with); the account comes back only through support.
   */

  $: suspension = ($userStore?.suspension ?? '').trim()
</script>

{#if suspension}
  <wa-callout variant="danger" class="wa-callout-padded wa-callout-subtle-border mb-4" data-testid="account-suspended">
    <wa-icon slot="icon" name="ban"></wa-icon>
    <div class="text-start flex flex-col gap-2">
      <strong>Your account is suspended.</strong>
      <div>{suspension}</div>
      <div>
        Your instances will not run until it is lifted. Email
        <a href="mailto:ben@pockethost.io" class="underline">ben@pockethost.io</a>
        from any address you can receive mail at, or ask on
        <a href="https://discord.gg/nVTxCMEcGT" class="underline" target="_blank" rel="noopener">Discord</a>.
      </div>
    </div>
  </wa-callout>
{/if}
