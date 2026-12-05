<script lang="ts">
  /**
   * The payment methods PocketHost takes through its checkout, shown as brand marks where PayPal subscribers are asked
   * to switch. Visa, Mastercard, Apple Pay and Google Pay are Font Awesome's free brand icons (Web Awesome's `brands`
   * family, the set the navbar already uses). Font Awesome has no mark for Link, so it is a plain badge.
   */
  const brands = [
    { name: 'cc-visa', label: 'Visa' },
    { name: 'cc-mastercard', label: 'Mastercard' },
    { name: 'cc-apple-pay', label: 'Apple Pay' },
    { name: 'google-pay', label: 'Google Pay' },
  ]
</script>

<div class="flex flex-wrap items-center gap-3 text-white/90" aria-label="Payment methods we accept">
  {#each brands as brand (brand.name)}
    <wa-icon name={brand.name} family="brands" label={brand.label} style="font-size: 2rem;"></wa-icon>
  {/each}
  <span class="link-badge" title="Link">Link</span>
</div>

<style>
  .link-badge {
    display: inline-flex;
    align-items: center;
    height: 1.5rem;
    padding: 0 0.5rem;
    border-radius: 0.25rem;
    background: #00d66f;
    color: #011e0f;
    font-weight: 700;
    font-size: 0.875rem;
    line-height: 1;
  }
</style>
