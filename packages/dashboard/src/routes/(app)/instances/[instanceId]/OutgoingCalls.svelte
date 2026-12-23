<script lang="ts">
  import OutgoingAddressList from '$components/OutgoingAddressList.svelte'
  import { addressWords, allAddresses } from '$util/outgoingAddresses'
  import { outgoingOfEdge } from '$util/regions'
  import { instance } from './store'

  $: addresses = outgoingOfEdge($instance.edge)
  $: count = allAddresses($addresses).length
  $: words = addressWords(count)
</script>

{#if $addresses && count > 0}
  <section id="outgoing-calls">
    <header class="dashboard-page-header">
      <h2 class="dashboard-page-title">Outgoing calls</h2>
    </header>
    <div class="flex flex-col gap-2">
      <p class="text-sm text-white/60">This instance's calls to other services come from:</p>
      <OutgoingAddressList addresses={$addresses} />
      <p class="text-sm text-white/60">
        {words.either}If a service only accepts certain IP addresses, {words.add} there. The {words.change} can change if
        we replace the server.
        <a href="/docs/duplicate-instance#outgoing-calls" target="_blank" class="text-primary hover:underline">Docs</a>
      </p>
    </div>
  </section>
{/if}
