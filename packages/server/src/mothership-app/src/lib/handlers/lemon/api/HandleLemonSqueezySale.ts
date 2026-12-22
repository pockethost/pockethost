import {
  billingItemFromLsOrder,
  billingItemFromLsSubscription,
  isCompleteLsSubscription,
  isLsDisputeEvent,
  isLsSubscriptionEnded,
  isRecurringLsOrder,
  lsDisputeSummary,
  lsMovedSubscriptionPlan,
  type BillingItem,
  type LsOrderResource,
  type LsSubscriptionResource,
} from '$common/billing/billingItems'
import {
  isPaidRenewalInvoice,
  loyaltyEndingEmail,
  loyaltyPurchaseEmail,
  loyaltyRenewalEmail,
  resumeToken,
  type LoyaltyEmail,
  type LoyaltyEndingEmail,
} from '$common/billing/loyalty'
import { mkLog } from '$util/Logger'
import { mkAudit } from '$util/mkAudit'
import { mkNotifier } from '$util/mkNotifier'
import { mothershipPublicUrl } from '$util/mothershipUrl'
import {
  createBuyerAccount,
  rememberBrowserClaim,
  sendClaimEmail,
  sendPurchaseAddedEmail,
} from '../lib/accountClaimStore'
import {
  ensureUserBootstrapped,
  findBillingItemRecord,
  findUserByCheckoutEmail,
  loadBillingItems,
  loadLsReplacements,
  reconcileUser,
  rememberLsEmails,
  upsertBillingItem,
  upsertLsSubscription,
} from '../lib/billingStore'
import { syncLoyalty } from '../lib/loyaltyStore'
import { lsCancelSubscription, lsSubscription, lsSubscriptionsByOrderId } from '../lib/lsApi'

type LsWebhookPayload = {
  meta?: { event_name?: string; custom_data?: { user_id?: string; claim?: string } }
  data?: { id?: string | number; type?: string; attributes?: Record<string, any> }
}

type SaleContext = {
  event_name?: string
  type?: string
  resource_id?: string
  user_id?: string
  user_email?: string
  user_id_source?: 'custom_data' | 'billing_item' | 'email' | 'create'
  /** Pay-first: the sale came from a guest checkout (custom_data.claim). */
  guest_checkout?: boolean
  account_created?: boolean
  product_name?: string
  variant_name?: string
  quantity?: number
  slots_before?: number
  slots_after?: number
  bootstrapped?: boolean
  stale_event_skipped?: boolean
  bonus_before?: number
  bonus_after?: number
  bonus_error?: string
  /** The subscription was moved to Stripe (a PayPal move): its cancel is not a customer leaving. */
  moved_to_stripe?: boolean
  recancelled?: boolean
  recancel_error?: string
  /**
   * The parts of the webhook payload that reconcile reads back as an ownership claim (`lsClaimsFromAudit`): the
   * checkout's `user_id` and the resource it is about.
   */
  data?: {
    meta: { custom_data: { user_id?: string } }
    data: { type?: string; id?: string; attributes: { user_email?: string; subscription_id?: unknown } }
  }
}

/** Events that post to the lemon_cancel_discord template. */
const CANCEL_EVENTS = [`subscription_cancelled`]
/** Events that post to the lemon_refund_discord template (a refund isn't a cancellation). */

const REFUND_EVENTS = [`order_refunded`, `subscription_payment_refunded`]

/**
 * Lemon Squeezy webhook. Every event updates the one billing item it is about (subscription or lifetime order), then
 * the user's slot count is recomputed from all of their billing items. Users may hold any number of subscriptions
 * (PayPal subscriptions cannot change quantity, so adding slots means buying another one) — they are summed, never
 * overwritten.
 */
export const HandleLemonSqueezySale = (e: core.RequestEvent) => {
  const log = mkLog(`ls`)
  const audit = mkAudit(log, $app)
  const context: SaleContext = {}

  try {
    const secret = process.env.LS_WEBHOOK_SECRET
    if (!secret) {
      throw new Error(`No secret`)
    }

    const raw = readerToString(e.request.body)
    const signature = e.request.header.get('X-Signature')
    if (!signature || !$security.equal($security.hs256(raw, secret), signature)) {
      throw new BadRequestError(`Invalid signature`)
    }

    const payload = JSON.parse(raw) as LsWebhookPayload
    log(`payload`, JSON.stringify(payload, null, 2))

    context.event_name = payload.meta?.event_name
    context.type = payload.data?.type
    context.resource_id = `${payload.data?.id ?? ''}`
    const attrs = payload.data?.attributes || {}
    context.data = {
      meta: { custom_data: { user_id: payload.meta?.custom_data?.user_id } },
      data: {
        type: context.type,
        id: context.resource_id,
        attributes: { user_email: attrs.user_email, subscription_id: attrs.subscription_id },
      },
    }
    if (!context.event_name || !context.type) {
      throw new Error(`Missing event name or type`)
    }

    /** Resolve the LS subscriptions this event is about, plus a lifetime order item if any. */
    const resolveResources = (): { subscriptions: LsSubscriptionResource[]; order?: BillingItem } => {
      switch (context.type) {
        case `subscriptions`: {
          const sub = payload.data as LsSubscriptionResource
          if (isCompleteLsSubscription(sub)) return { subscriptions: [sub] }
          // During checkout LS sends an early subscription_updated with product/variant/order still null. Read the
          // subscription as LS has it now; if it is still incomplete, subscription_created will follow with it.
          const full = lsSubscription(sub.id)
          return { subscriptions: isCompleteLsSubscription(full) ? [full] : [] }
        }
        case `subscription-invoices`:
          return { subscriptions: [lsSubscription(attrs.subscription_id)] }
        case `orders`: {
          const order = payload.data as LsOrderResource
          if (isRecurringLsOrder(order)) {
            // Covers stores where subscription_* webhooks are not enabled yet.
            return { subscriptions: lsSubscriptionsByOrderId(order.id) }
          }
          const item = billingItemFromLsOrder(order)
          if (!item) {
            const i = attrs.first_order_item || {}
            throw new Error(`Product and variant not found: ${i.product_id}-${i.variant_id}`)
          }
          return { subscriptions: [], order: item }
        }
        default:
          return { subscriptions: [] }
      }
    }

    if (isLsDisputeEvent(context.event_name)) {
      // Chargebacks: billing follows from the order/subscription events; here someone needs to know.
      const summary = lsDisputeSummary(context.event_name!, payload.data)
      const url = process.env.DISCORD_STREAM_CHANNEL_URL
      if (url) {
        try {
          $http.send({
            url,
            method: `POST`,
            body: JSON.stringify({ content: `:warning: ${summary}` }),
            headers: { 'content-type': `application/json` },
            timeout: 5,
          })
        } catch (err) {
          log(`dispute discord alert failed`, `${err}`)
        }
      }
      audit(`LS`, `${summary}.`, context)
      return e.json(200, { status: `ok` })
    }

    if (![`subscriptions`, `subscription-invoices`, `orders`].includes(context.type)) {
      audit(`LS`, `Ignored unsupported event ${context.event_name} (${context.type}).`, context)
      return e.json(200, { status: `ignored` })
    }

    const { subscriptions, order } = resolveResources()
    if (context.type === `subscriptions` && !subscriptions.length) {
      audit(`LS`, `Skipped ${context.event_name}: subscription ${context.resource_id} not complete yet.`, context)
      return e.json(200, { status: `ignored` })
    }
    const first = subscriptions[0]
    const firstAttrs = (first?.attributes || {}) as Record<string, any>
    context.product_name = order?.product_name || firstAttrs.product_name || attrs.product_name || ``
    context.variant_name = order?.variant_name || firstAttrs.variant_name || attrs.variant_name || ``
    context.quantity =
      order?.quantity || firstAttrs.first_subscription_item?.quantity || attrs.first_order_item?.quantity

    // A subscription that stopped renewing and matches no account belonged to a deleted account: skip it.
    const ended = !!first && isLsSubscriptionEnded(context.event_name, firstAttrs.status)
    const userRec = (() => {
      const customUserId = payload.meta?.custom_data?.user_id
      if (customUserId) {
        context.user_id_source = `custom_data`
        try {
          return $app.findRecordById(`users`, customUserId)
        } catch {
          if (ended) return null
          throw new Error(`User ${customUserId} not found`)
        }
      }

      const known = first
        ? findBillingItemRecord($app, { provider: `lemonsqueezy`, kind: `subscription`, external_id: `${first.id}` })
        : order && findBillingItemRecord($app, order)
      if (known) {
        context.user_id_source = `billing_item`
        try {
          return $app.findRecordById(`users`, known.getString(`user`))
        } catch (err) {
          if (ended) return null
          throw err
        }
      }

      const email = `${attrs.user_email || firstAttrs.user_email || ''}`.trim()
      if (!email) throw new Error(`No user ID or checkout email`)
      // The account email, or an account that lists it as an alternate LS email.
      const match = findUserByCheckoutEmail($app, email)
      if (match) {
        context.user_id_source = `email`
        return match
      }
      if (ended) return null
      // Pay first: a guest checkout (custom_data.claim) with no account for its email makes one from the order email;
      // the buyer claims it on /claim. Other unmatched sales still fail, as before, for reconcile to sort out.
      const claim = payload.meta?.custom_data?.claim
      if (!claim) throw new Error(`No PocketHost user for checkout email ${email}`)
      const { user, created } = createBuyerAccount($app, email, claim, log)
      context.user_id_source = created ? `create` : `email`
      context.account_created = created
      return user
    })()
    if (!userRec) {
      audit(`LS`, `Skipped ${context.event_name}: subscription ${first?.id} has ended and matches no account.`, context)
      return e.json(200, { status: `ignored` })
    }
    context.user_id = userRec.id
    context.user_email = userRec.getString(`email`)
    const guestClaim = payload.meta?.custom_data?.claim
    context.guest_checkout = !!guestClaim

    // Customers often check out under a different email. When checkout data (or an existing row) ties this event to
    // the user, remember that LS email so later syncs find their other purchases too.
    if (context.user_id_source !== `email`) {
      rememberLsEmails($app, userRec, [attrs.user_email, firstAttrs.user_email].filter(Boolean))
    }

    context.bootstrapped = ensureUserBootstrapped($app, userRec)

    for (const sub of subscriptions) {
      const { skipped } = upsertLsSubscription($app, userRec.id, sub)
      if (skipped) context.stale_event_skipped = true
    }
    if (order) {
      upsertBillingItem($app, userRec.id, order, { providerData: attrs })
    }

    // A subscription the customer moved to Stripe: the move cancelled it, so stay quiet (no cancel email or post), and if
    // Lemon Squeezy says it renews again (resumed in its portal) cancel it again so it never charges beside Stripe.
    const moved = !!first && `${first.id}` in loadLsReplacements($app, userRec.id)
    const movePlan = lsMovedSubscriptionPlan(context.event_name, moved, firstAttrs)
    context.moved_to_stripe = moved || undefined
    if (movePlan.recancel) {
      try {
        const sub = lsCancelSubscription(first!.id)
        if (sub) upsertLsSubscription($app, userRec.id, sub)
        context.recancelled = true
      } catch (err) {
        context.recancel_error = `${err}`
        log(`re-cancel of moved subscription failed`, `${err}`)
      }
    }

    const { before, after } = reconcileUser($app, userRec)
    context.slots_before = before
    context.slots_after = after

    // Loyalty bonus follows the same billing state (plus paid renewal counts from LS). A failure here must not fail the
    // billing update: it is audited, and the next event or the backfill corrects it.
    let loyalty: ReturnType<typeof syncLoyalty> | undefined
    try {
      loyalty = syncLoyalty($app, userRec.id)
      context.bonus_before = loyalty.before
      context.bonus_after = loyalty.bonus
    } catch (err) {
      context.bonus_error = `${err}`
      log(`loyalty sync failed`, `${err}`)
    }

    // Pay-first emails, once per checkout (the first event that created or matched the account). Always to the billing
    // email: the claim link for a new account, or "added to your account" when the email matched one.
    const billingEmail = `${attrs.user_email || firstAttrs.user_email || ''}`.trim()
    try {
      if (context.account_created && billingEmail) {
        sendClaimEmail($app, userRec, billingEmail, log)
      } else if (guestClaim && context.user_id_source === `email` && billingEmail) {
        if (userRec.getString(`claim_hash`) !== $security.sha256(`${guestClaim}`)) {
          rememberBrowserClaim($app, userRec, guestClaim)
          if (!userRec.getBool(`claim_open`)) sendPurchaseAddedEmail($app, userRec, billingEmail, log)
        }
      }
    } catch (err) {
      log(`claim email failed`, `${err}`)
    }

    const notify = mkNotifier(log, $app)
    /** Notify once per template, user and subscription (resource_id). */
    const notifyOnce = (channel: `lemonbot`, slug: string, ctx: SaleContext) => {
      try {
        const tpl = $app.findFirstRecordByData(`message_templates`, `slug`, slug)
        const sent = $app.findRecordsByFilter(
          `notifications`,
          `user = {:user} && message_template = {:tpl} && payload ~ {:ref}`,
          ``,
          1,
          0,
          { user: userRec.id, tpl: tpl.id, ref: `"resource_id":"${ctx.resource_id}"` }
        )
        if (!sent.length) notify(channel, slug, userRec.id, ctx)
      } catch (err) {
        log(`${slug} notice failed`, `${err}`)
      }
    }
    if (context.event_name === `order_created`) {
      notify(`lemonbot`, `lemon_order_discord`, userRec.id, context)
    } else if (movePlan.announce || movePlan.recancel) {
      // Lemon Squeezy sends subscription_cancelled more than once for one move; post the move once.
      notifyOnce(`lemonbot`, movePlan.recancel ? `lemon_move_recancel_discord` : `lemon_move_discord`, context)
    } else if (CANCEL_EVENTS.includes(context.event_name) && !movePlan.quiet) {
      notify(`lemonbot`, `lemon_cancel_discord`, userRec.id, context)
    } else if (REFUND_EVENTS.includes(context.event_name)) {
      notify(`lemonbot`, `lemon_refund_discord`, userRec.id, context)
    }

    // Loyalty emails, each sent once per `ref` (LS may resend, and several subscriptions may renew in one month).
    const sendLoyaltyEmail = (email: LoyaltyEmail | LoyaltyEndingEmail | null) => {
      if (!email) return
      try {
        const tpl = $app.findFirstRecordByData(`message_templates`, `slug`, email.template)
        const sent = $app.findRecordsByFilter(
          `notifications`,
          `user = {:user} && message_template = {:tpl} && payload ~ {:ref}`,
          ``,
          1,
          0,
          { user: userRec.id, tpl: tpl.id, ref: `"loyalty_ref":"${email.ref}"` }
        )
        if (!sent.length) notify(`email`, email.template, userRec.id, { ...email.vars, loyalty_ref: email.ref })
      } catch (err) {
        log(`${email.template} email failed`, `${err}`)
      }
    }
    if (loyalty && context.event_name === `subscription_payment_success` && isPaidRenewalInvoice(attrs)) {
      sendLoyaltyEmail(loyaltyRenewalEmail(loyalty))
    }
    if (loyalty && context.event_name === `subscription_created` && first) {
      const sku = billingItemFromLsSubscription(first)?.sku
      if (sku) sendLoyaltyEmail(loyaltyPurchaseEmail(loyalty, sku, `subscription:${first.id}`))
    }
    if (loyalty && context.event_name === `order_created` && order) {
      sendLoyaltyEmail(loyaltyPurchaseEmail(loyalty, order.sku, `order:${context.resource_id}`))
    }
    // Cancel ("sorry to see you go", with a one-click resume link) and expiry ("last chance"), only when that
    // subscription ending breaks the account's chain.
    if (
      first &&
      !movePlan.quiet &&
      (context.event_name === `subscription_cancelled` || context.event_name === `subscription_expired`)
    ) {
      try {
        const id = `${first.id}`
        sendLoyaltyEmail(
          loyaltyEndingEmail(
            context.event_name === `subscription_cancelled` ? `cancel` : `expired`,
            loadBillingItems($app, userRec.id),
            id,
            firstAttrs.ends_at || undefined,
            new Date(),
            userRec.getFloat(`subscription_quantity`),
            {
              resume: `${mothershipPublicUrl()}/api/loyalty/resume?t=${encodeURIComponent(
                resumeToken($security.hs256, `${process.env.LS_WEBHOOK_SECRET || ''}`, id)
              )}`,
              pricing: `https://pockethost.io/pricing`,
            }
          )
        )
      } catch (err) {
        log(`loyalty ending email failed`, `${err}`)
      }
    }

    const bonusMsg =
      context.bonus_before !== undefined && context.bonus_before !== context.bonus_after
        ? ` Loyalty bonus ${context.bonus_before} → ${context.bonus_after}.`
        : context.bonus_error
          ? ` Loyalty sync failed.`
          : ``
    const moveMsg = context.recancelled
      ? ` Moved to Stripe: cancelled again.`
      : context.recancel_error
        ? ` Moved to Stripe: re-cancel FAILED.`
        : moved
          ? ` Moved to Stripe.`
          : ``
    audit(`LS`, `${context.event_name}: slots ${before} → ${after}.${bonusMsg}${moveMsg}`, context)
    return e.json(200, { status: 'ok' })
  } catch (err) {
    audit(`LS_ERR`, `${err}`, context)
    return e.json(500, { status: `error`, error: `${err}` })
  }
}
