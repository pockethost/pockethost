<script lang="ts">
  // The instance's Settings tab: everything an owner configures, as sections on one page.
  import DomainSection from './domain/Section.svelte'
  import Options from './Options.svelte'
  import OutgoingCalls from './OutgoingCalls.svelte'
  import SecretsSection from './secrets/Section.svelte'
  import { instance } from './store'
  import WebhooksSection from './webhooks/Section.svelte'
  import { onMount } from 'svelte'

  // Old links (/secrets, /dev, ...) redirect here with a #section. The sections render only after the instance has
  // loaded, after the browser's own jump to the hash, so scroll once they exist.
  onMount(() => {
    const hash = location.hash.slice(1)
    if (!hash) return
    const t = setTimeout(() => document.getElementById(hash)?.scrollIntoView({ block: 'start' }), 50)
    return () => clearTimeout(t)
  })
</script>

<svelte:head>
  <title>{$instance.subdomain} settings - PocketHost</title>
</svelte:head>

<div class="settings-sections">
  <section id="secrets"><SecretsSection /></section>
  <section id="webhooks"><WebhooksSection /></section>
  <section id="domain"><DomainSection /></section>
  <OutgoingCalls />
  <section id="options"><Options /></section>
</div>

<style>
  .settings-sections {
    display: flex;
    flex-direction: column;
    gap: 3rem;
    max-width: 48rem;
  }

  .settings-sections > :global(section) {
    scroll-margin-top: 1.5rem;
  }

  .settings-sections > :global(section + section) {
    padding-top: 3rem;
    border-top: 1px solid rgb(255 255 255 / 0.08);
  }
</style>
