<script lang="ts">
  import { page } from '$app/stores'
  import TabbedFeatureLayout from '$components/TabbedFeatureLayout.svelte'
  import type { FeatureTabNavSection } from '$lib/dashboard/featureTabTypes'

  $: pathname = $page.url.pathname
  $: isAccountActive = pathname === '/account' || pathname === '/account/'
  $: isKeysActive = pathname.startsWith('/account/keys')
  $: isTokensActive = pathname.startsWith('/account/tokens')
  $: isTrustedIpsActive = pathname.startsWith('/account/trusted-ips')
  $: isDpaActive = pathname.startsWith('/account/dpa')

  $: sections = [
    {
      items: [
        { href: '/account', label: 'Account', icon: 'user', isActive: isAccountActive },
        { href: '/account/keys', label: 'Keys', icon: 'key', isActive: isKeysActive },
        { href: '/account/tokens', label: 'API Tokens', icon: 'code', isActive: isTokensActive },
        {
          href: '/account/trusted-ips',
          label: 'Trusted IPs',
          icon: 'shield-halved',
          isActive: isTrustedIpsActive,
        },
        { href: '/account/dpa', label: 'Data Processing', icon: 'file-signature', isActive: isDpaActive },
      ],
    },
  ] satisfies FeatureTabNavSection[]
</script>

<TabbedFeatureLayout title="Settings" {sections}>
  {#key pathname}
    <slot />
  {/key}
</TabbedFeatureLayout>
