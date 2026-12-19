<script lang="ts">
  import { assertExists } from '@pockethost/server/common'
  import { instance } from '../store'
  import LoggingInner from './LoggingInner.svelte'

  assertExists($instance, `Expected instance here`)
  const { subdomain } = $instance
</script>

<svelte:head>
  <title>{subdomain} logs - PocketHost</title>
</svelte:head>

<LoggingInner />
