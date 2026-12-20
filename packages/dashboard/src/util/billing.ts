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
  const sku = resolveProviderSku('lemonsqueezy', pvId)
  if (!sku) throw new Error(`Unknown plan`)
  const origin = window.location.origin
  const { url, claim } = await post<{ url: string; claim?: string }>(`${BILLING}/checkout`, {
    sku,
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
  const skus = CANCELABLE_SKUS.map((s) => `sku = "${s}"`).join(' || ')
  const items = await client()
    .client.collection('_billing_items')
    .getFullList({
      filter: `kind = "subscription" && (status = "active" || status = "trialing" || status = "past_due") && (${skus})`,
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

/** A Lemon Squeezy PayPal subscription that can move to Stripe (the mothership's GET /api/billing/ls-move). */
export type MovableSubscription = {
  item: string
  sku: string
  name: string
  quantity: number
  status: string
  renewsAt?: string
  /** The day of the first Stripe charge (Lemon Squeezy's renewal); absent means charged at checkout. */
  firstChargeAt?: string
  /** False when the plan has no Stripe price yet: support moves it by hand. */
  available: boolean
}

/** The page that moves PayPal subscriptions, linked from the dashboard callout and the bulk mail. */
export const MOVE_BILLING_PATH = '/account/move-billing'

/**
 * The account's Lemon Squeezy PayPal subscriptions still to move. Lemon Squeezy stops processing March 31, 2027, and
 * its move to Stripe can't take PayPal, so these customers check out once on Stripe.
 */
export const movableSubscriptions = async (): Promise<MovableSubscription[]> => {
  const { subscriptions } = await client().client.send<{ subscriptions: MovableSubscription[] }>(
    `/api/billing/ls-move`,
    { method: 'GET' }
  )
  return subscriptions
}

/**
 * Move one PayPal subscription: Stripe's checkout for the same plan and quantity, free until the day Lemon Squeezy
 * would have renewed it. The mothership cancels the Lemon Squeezy subscription once the Stripe one starts.
 */
export const startMoveBilling = async (item: string) => {
  const origin = window.location.origin
  const { url } = await post<{ url: string }>(`/api/billing/ls-move`, {
    item,
    successUrl: `${origin}${MOVE_BILLING_PATH}?moved=1`,
    cancelUrl: `${origin}${MOVE_BILLING_PATH}`,
  })
  window.location.href = url
}

/**
 * Whether the signed-in account can buy Lifetime Lite (the mothership's GET /api/billing/lifetime-lite), and why:
 * `hacker` (the free Hacker plan retires February 6, 2027) or `comeback` (paid before).
 */
export type LifetimeLite = { eligible: boolean; audience?: 'hacker' | 'comeback'; endsAt: string; reason?: string }

/**
 * Lifetime Lite: one lifetime instance for $99 (6 instances with the loyalty bonus), not on the pricing page, until the
 * end of February 6, 2027. The mothership decides who qualifies; the dashboard only asks.
 */
export const lifetimeLite = async (): Promise<LifetimeLite> =>
  client().client.send<LifetimeLite>(`/api/billing/lifetime-lite`, { method: 'GET' })

/** Start the Lifetime Lite Stripe checkout. The mothership refuses an account that doesn't qualify. */
export const startLifetimeLite = async () => {
  const origin = window.location.origin
  const { url } = await post<{ url: string }>(`/api/billing/lifetime-lite`, {
    successUrl: `${origin}${AFTER_CHECKOUT_PATH}`,
    cancelUrl: `${origin}/dashboard`,
  })
  window.location.href = url
}
