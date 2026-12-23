<script lang="ts">
  import type { OutgoingAddresses } from '$util/outgoingAddresses'

  interface Props {
    addresses: OutgoingAddresses
  }
  let { addresses }: Props = $props()
</script>

<!-- Selectable text, one address a line, for copying into a service's allowlist. -->
<ul class="flex flex-col gap-1 text-sm text-white/70">
  {#each addresses.ipv4 as ip (ip)}<li>IPv4: <code class="text-white break-all">{ip}</code></li>{/each}
  {#each addresses.ipv6 as ip (ip)}<li>IPv6: <code class="text-white break-all">{ip}</code></li>{/each}
</ul>
