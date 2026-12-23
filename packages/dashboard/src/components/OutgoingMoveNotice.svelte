<script lang="ts">
  import OutgoingAddressList from '$components/OutgoingAddressList.svelte'
  import { addressWords, allAddresses, orList, type OutgoingAddresses } from '$util/outgoingAddresses'

  /**
   * The move wizard's step 1: an app's outgoing calls come from other addresses in the region it moves to. Shown to
   * everyone, since the move checks can't read every call.
   */
  interface Props {
    /** Where calls come from today. */
    from: OutgoingAddresses | undefined
    /** Where they come from in the chosen region. */
    to: OutgoingAddresses | undefined
  }
  let { from, to }: Props = $props()

  let old = $derived(orList(allAddresses(from)))
  let count = $derived(allAddresses(to).length)
  let words = $derived(addressWords(count))
</script>

<div class="rounded-lg border border-white/10 bg-black/30 p-3 flex flex-col gap-2" data-testid="outgoing-move-notice">
  {#if to && count > 0}
    <p class="text-sm text-white/70">
      Your app's outgoing calls will come from {count === 1 ? 'a new IP address' : 'new IP addresses'}{old
        ? ` instead of ${old}`
        : ''}:
    </p>
    <OutgoingAddressList addresses={to} />
    <p class="text-sm text-white/70">
      {words.either}If a service you call only accepts certain IP addresses, {words.add} there before you complete the migration.
      Keep the old one until then. The new {words.change} can change if we replace the server.
      <a href="/docs/duplicate-instance#outgoing-calls" target="_blank" class="text-primary hover:underline"
        >Outgoing calls</a
      >
    </p>
  {:else}
    <p class="text-sm text-white/70">
      Your app's outgoing calls will come from a new IP address. If a service you call only accepts certain IP
      addresses, <a href="/support" class="text-primary hover:underline">contact support</a> for the new one before you complete
      the migration.
    </p>
  {/if}
</div>
