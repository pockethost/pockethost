/**
 * Billing, in one place. Every billing call in the dashboard goes through here, never to a provider directly. New
 * purchases go through PocketOne's Billing on the mothership (`/api/_c/billing/v1/`), which sells through Stripe; Lemon
 * Squeezy takes no new sales, and its subscriptions are cancelled through the mothership's own route until they move.
 */
import { client } from '$src/pocketbase-client'
import { ClientResponseError, resolveProviderSku } from '@pockethost/server/common'
export { INSTANCE_ANNUAL_PV_ID, INSTANCE_LIFETIME_PV_ID, INSTANCE_MONTHLY_PV_ID } from '@pockethost/server/common'

/** Where a customer goes after paying: the dashboard, which waits for the payment and then offers "New instance". */
export const AFTER_CHECKOUT_PATH = '/dashboard?paid=1'
/** Where a guest goes after paying: claim the account the payment created. */
export const CLAIM_PATH = '/claim'
/** Where a buyer goes back to when they leave the checkout. */
const CANCEL_PATH = '/pricing'

const BILLING = '/api/_c/billing/v1'
/** The monthly plans the in-app cancel stops. */
const CANCELABLE_SKUS = ['hosting.slot.recurring.month', 'hosting.slot.recurring.month.legacy']

const CLAIM_KEY = 'ph_claim'
/**
 * The browser claim token from a guest checkout. Kept in localStorage so a reload or the redirect fallback still has
 * it.
 */
export const savedClaim = () => {
  try {
    return localStorage.getItem(CLAIM_KEY) || ''
  } catch {
    return ''
  }
}
export const forgetClaim = () => {
  try {
    localStorage.removeItem(CLAIM_KEY)
  } catch {}
}
const saveClaim = (claim: string) => {
  try {
    localStorage.setItem(CLAIM_KEY, claim)
  } catch {}
}

/** POST to the mothership, with the server's message on failure. */
const post = async <T>(path: string, body?: Record<string, unknown>) => {
  try {
    return await client().client.send<T>(path, { method: 'POST', body })
  } catch (err) {
    if (err instanceof ClientResponseError) throw new Error(err.response?.message || err.message)
    throw err
  }
}

/**
 * Start checkout for a plan: sends the browser to Stripe's checkout page, which returns to `nextPath`. Logged out, the
 * payment creates the account: the claim token is kept for /claim.
 */
export const startCheckout = async (pvId: string, nextPath: string) => {
  const product = resolveProviderSku('lemonsqueezy', pvId)
  if (!product) throw new Error(`Unknown plan`)
  const origin = window.location.origin
  const { url, claim } = await post<{ url: string; claim?: string }>(`${BILLING}/checkout`, {
    product,
    successUrl: `${origin}${nextPath}`,
    cancelUrl: `${origin}${CANCEL_PATH}`,
  })
  if (claim) saveClaim(claim)
  window.location.href = url
}

export type CancelMembershipResult = {
  status: string
  endsAt: string | null
}

type BillingItem = { id: string; endsAt?: string }

/** HandleLemonSqueezyCancel's message for an account with no Lemon Squeezy subscription to cancel. */
const NOTHING_TO_CANCEL = `No cancellable membership on this account`

/**
 * Cancel every monthly subscription on the account at the end of its period: Billing's, and any Lemon Squeezy ones (the
 * mothership's route). Fails only when there's nothing to cancel.
 */
export const cancelMembership = async (): Promise<CancelMembershipResult> => {
  const products = CANCELABLE_SKUS.map((s) => `product = "${s}"`).join(' || ')
  const items = await client()
    .client.collection('_billing_items')
    .getFullList({
      filter: `kind = "subscription" && (status = "active" || status = "trialing" || status = "past_due") && (${products})`,
    })
  const ends: string[] = []
  for (const it of items) {
    const done = await post<BillingItem>(`${BILLING}/cancel`, { item: it.id, atPeriodEnd: true })
    if (done.endsAt) ends.push(done.endsAt)
  }
  try {
    const ls = await post<CancelMembershipResult>(`/api/ls/cancel`)
    if (ls.endsAt) ends.push(ls.endsAt)
  } catch (err) {
    // the route answers this when no Lemon Squeezy subscription is left to cancel
    if (!items.length || !(err instanceof Error) || err.message !== NOTHING_TO_CANCEL) throw err
  }
  return { status: `cancelled`, endsAt: ends.sort().pop() || null }
}
