import {
  baselineExternalId,
  baselineItemFromUser,
  billingItemFromLsOrder,
  billingItemFromLsSubscription,
  endReplacedItems,
  isBaselineExternalId,
  LS_MOVE_KEY,
  reconcileEntitlement,
  type BillingItem,
  type LsSubscriptionResource,
  type ReconciledEntitlement,
} from '$common/billing/billingItems'
import { lsOrdersByEmail, lsSubscriptionsByEmail } from './lsApi'

const COLLECTION = `billing_items`

/** PB stores dates as `2026-12-01 00:00:00.000Z`; normalize to ISO so Goja's Date parses it. */
const isoOrUndefined = (value: string) => (value ? value.replace(' ', 'T') : undefined)

/**
 * When the purchase started, from the stored provider payload: LS `created_at` (subscriptions and orders keep their LS
 * attributes there), or Stripe's `created` (unix seconds) on a stored Stripe object.
 */
const storedCreatedAt = (rec: core.Record) => {
  try {
    const data = JSON.parse(rec.getString(`provider_data`) || `null`)
    if (data?.created_at) return `${data.created_at}`
    if (typeof data?.created === `number` && data.created > 0) return new Date(data.created * 1000).toISOString()
    return undefined
  } catch {
    return undefined
  }
}

const toItem = (rec: core.Record): BillingItem => ({
  provider: rec.getString(`provider`) as BillingItem['provider'],
  kind: rec.getString(`kind`) as BillingItem['kind'],
  external_id: rec.getString(`external_id`),
  sku: rec.getString(`sku`) as BillingItem['sku'],
  quantity: rec.getInt(`quantity`),
  status: rec.getString(`status`),
  starts_at: storedCreatedAt(rec),
  ends_at: isoOrUndefined(rec.getString(`ends_at`)),
  renews_at: isoOrUndefined(rec.getString(`renews_at`)),
  variant_id: rec.getString(`variant_id`),
  product_name: rec.getString(`product_name`),
  variant_name: rec.getString(`variant_name`),
})

export const findBillingItemRecord = (app: core.App, item: Pick<BillingItem, 'provider' | 'kind' | 'external_id'>) => {
  try {
    return app.findFirstRecordByFilter(
      COLLECTION,
      `provider = {:provider} && kind = {:kind} && external_id = {:external_id}`,
      { provider: item.provider, kind: item.kind, external_id: item.external_id }
    )
  } catch {
    return undefined
  }
}

export const loadBillingItemRecords = (app: core.App, userId: string) =>
  app
    .findRecordsByFilter(COLLECTION, `user = {:user}`, `created`, 0, 0, { user: userId })
    .filter((r): r is core.Record => !!r)

/**
 * Billing's statuses (PocketOne ext/billing, payments/v1) in the Lemon Squeezy words `isBillingItemActive` reads, so a
 * Billing item counts exactly when Billing counts it. The same table is in the Go side (mothership_billing.go).
 */
const BILLING_V1_STATUS: Record<string, Record<string, string>> = {
  subscription: { trialing: `on_trial`, active: `active`, past_due: `past_due`, cancelling: `cancelled` },
  order: { paid: `paid`, partially_refunded: `partial_refund` },
  manual: { active: `active` },
}

/**
 * How many instances one unit of a Billing SKU gives: its `grants.instances` in `_billing_skus` (250 for a legacy
 * unlimited plan, sold at one unit), or 1 when the SKU or its grant isn't there. skuInstances in
 * mothership_billing.go.
 */
const skuInstances = (app: core.App, sku: string): number => {
  try {
    const grants = JSON.parse(app.findFirstRecordByData(`_billing_skus`, `key`, sku).getString(`grants`) || `{}`)
    return typeof grants?.instances === `number` ? grants.instances : 1
  } catch {
    return 1
  }
}

/**
 * The user's items in Billing's `_billing_items` (purchases through PocketOne's Billing extension), as billing items.
 * They count toward the user's instances (reconcileUser) but are never written back to `billing_items`.
 */
export const loadBillingV1Items = (app: core.App, userId: string): BillingItem[] =>
  app
    // Billing stores the owner's collection by id
    .findRecordsByFilter(`_billing_items`, `owner_collection = {:coll} && owner = {:owner}`, `created`, 0, 0, {
      coll: app.findCollectionByNameOrId(`users`).id,
      owner: userId,
    })
    .filter((r): r is core.Record => !!r)
    .map((rec) => {
      const kind = rec.getString(`kind`) as BillingItem['kind']
      const sku = rec.getString(`sku`)
      return {
        provider: (rec.getString(`processor`) || `manual`) as BillingItem['provider'],
        kind,
        external_id: rec.getString(`external_id`),
        sku: sku as BillingItem['sku'],
        quantity: rec.getInt(`quantity`) * skuInstances(app, sku),
        status: BILLING_V1_STATUS[kind]?.[rec.getString(`status`)] ?? `ended`,
        starts_at: isoOrUndefined(rec.getString(`created`)),
        ends_at: isoOrUndefined(rec.getString(`ends_at`)),
        renews_at: isoOrUndefined(rec.getString(`renews_at`)),
      }
    })

/**
 * The Lemon Squeezy subscription a Billing item's note says it replaces (`ls_subscription_id=<id> ...`, written when
 * Lemon Squeezy's Migration Hub moved it; lsHubMovedFrom in mothership_ls_hub.go), or ``.
 */
export const lsHubMovedFrom = (note: string): string => {
  const prefix = `${LS_MOVE_KEY}=`
  return note.startsWith(prefix) ? (note.slice(prefix.length).split(` `)[0] ?? ``) : ``
}

/**
 * The Lemon Squeezy subscriptions the user's Billing items replace, each with when its Stripe subscription started: the
 * id is in the Stripe subscription's metadata, kept in the item's `data` (a PayPal move), or in the item's note (a
 * Migration Hub move).
 */
export const loadLsReplacements = (app: core.App, userId: string): Record<string, string> => {
  const out: Record<string, string> = {}
  const recs = app
    .findRecordsByFilter(
      `_billing_items`,
      `owner_collection = {:coll} && owner = {:owner} && kind = 'subscription'`,
      ``,
      0,
      0,
      { coll: app.findCollectionByNameOrId(`users`).id, owner: userId }
    )
    .filter((r): r is core.Record => !!r)
  for (const rec of recs) {
    let id = ``
    try {
      id = `${JSON.parse(rec.getString(`data`) || `null`)?.metadata?.[LS_MOVE_KEY] ?? ``}`
    } catch {}
    if (!id) id = lsHubMovedFrom(rec.getString(`note`))
    const at = isoOrUndefined(rec.getString(`created`))
    if (id && at) out[id] = at
  }
  return out
}

/** The user's `billing_items` rows. Billing's own items are in loadBillingV1Items. */
export const loadBillingItems = (app: core.App, userId: string): BillingItem[] =>
  loadBillingItemRecords(app, userId).map(toItem)

const storedOrderId = (rec: core.Record) => {
  try {
    return `${JSON.parse(rec.getString(`provider_data`) || `null`)?.order_id ?? ''}`
  } catch {
    return ``
  }
}

/** Every Lemon Squeezy row, with the user it is currently on (and, for subscriptions, the order that started it). */
export const loadAllLsBillingItems = (app: core.App): { userId: string; item: BillingItem; orderId: string }[] =>
  app
    .findRecordsByFilter(COLLECTION, `provider = 'lemonsqueezy'`, `created`, 0, 0)
    .filter((r): r is core.Record => !!r)
    .map((r) => ({
      userId: r.getString(`user`),
      item: toItem(r),
      orderId: r.getString(`kind`) === `subscription` ? storedOrderId(r) : ``,
    }))

/**
 * Insert or update one billing item. When `providerUpdatedAt` is given and the stored row is newer, the write is
 * skipped so out-of-order webhooks cannot roll state back.
 *
 * If the row sat on another user, that user's entitlement is recomputed right away, so a moved purchase is never left
 * counted on the account it left. `previousUser` names that account.
 */
export const upsertBillingItem = (
  app: core.App,
  userId: string,
  item: BillingItem,
  options: { providerData?: unknown; providerUpdatedAt?: string; note?: string } = {}
): { record: core.Record; skipped: boolean; previousUser?: string } => {
  const existing = findBillingItemRecord(app, item)
  if (existing && options.providerUpdatedAt) {
    // JSON fields come back from Goja as raw bytes; read them as a string and parse.
    const stored = (() => {
      try {
        return JSON.parse(existing.getString(`provider_data`) || `null`)?.updated_at
      } catch {
        return undefined
      }
    })()
    if (stored && new Date(stored).getTime() > new Date(options.providerUpdatedAt).getTime()) {
      return { record: existing, skipped: true }
    }
  }

  // Read before the write below: `rec` is the same record as `existing`.
  const previousUser = existing ? existing.getString(`user`) : ``
  const rec = existing || new Record(app.findCollectionByNameOrId(COLLECTION))
  rec.set(`user`, userId)
  rec.set(`provider`, item.provider)
  rec.set(`kind`, item.kind)
  rec.set(`external_id`, item.external_id)
  rec.set(`sku`, item.sku)
  rec.set(`quantity`, item.quantity)
  rec.set(`status`, item.status)
  rec.set(`ends_at`, item.ends_at || ``)
  rec.set(`renews_at`, item.renews_at || ``)
  rec.set(`variant_id`, item.variant_id || ``)
  rec.set(`product_name`, item.product_name || ``)
  rec.set(`variant_name`, item.variant_name || ``)
  if (options.note !== undefined) rec.set(`note`, options.note)
  if (options.providerData !== undefined) rec.set(`provider_data`, options.providerData)
  app.save(rec)
  if (previousUser && previousUser !== userId) {
    try {
      reconcileUser(app, app.findRecordById(`users`, previousUser))
    } catch {
      // the account it left was deleted: nothing to recompute
    }
    return { record: rec, skipped: false, previousUser }
  }
  return { record: rec, skipped: false }
}

export const upsertLsSubscription = (app: core.App, userId: string, sub: LsSubscriptionResource) => {
  const item = billingItemFromLsSubscription(sub)
  if (!item) {
    throw new Error(`Unknown Lemon Squeezy variant on subscription ${sub.id}`)
  }
  const attrs = (sub.attributes || {}) as any
  return {
    item,
    ...upsertBillingItem(app, userId, item, { providerData: attrs, providerUpdatedAt: attrs.updated_at }),
  }
}

export type LsSyncReport = {
  subscriptions: number
  orders: number
  /** Purchases found by email that another account already holds; left where they are. */
  heldElsewhere: string[]
  /** LS resources found by email whose variant PocketHost does not know (e.g. retired variants). */
  unknown: string[]
}

/** Pull every LS subscription + lifetime order for the user's email and upsert them. */
const lc = (s: unknown) => `${s ?? ''}`.trim().toLowerCase()

const readBillingLinks = (userRec: core.Record): any => {
  try {
    return JSON.parse(userRec.getString(`billing_links`) || `null`) || {}
  } catch {
    return {}
  }
}

/** Every email this user has bought under on Lemon Squeezy: the account email plus recorded alternates. */
export const lsEmailsFor = (userRec: core.Record): string[] => {
  const alt: unknown[] = readBillingLinks(userRec)?.lemonsqueezy?.emails || []
  return [...new Set([lc(userRec.getString(`email`)), ...alt.map(lc)])].filter(Boolean)
}

/**
 * Record LS checkout emails that differ from the account email. Only call with emails tied to this user by checkout
 * `custom_data.user_id` (or an existing billing item), never by email lookup. Returns true when something was added.
 */
export const rememberLsEmails = (app: core.App, userRec: core.Record, emails: string[]) => {
  const known = lsEmailsFor(userRec)
  const add = emails.map(lc).filter((e) => e && !known.includes(e))
  if (!add.length) return false
  const links = readBillingLinks(userRec)
  links.lemonsqueezy = links.lemonsqueezy || {}
  links.lemonsqueezy.emails = [...new Set([...(links.lemonsqueezy.emails || []).map(lc), ...add])]
  userRec.set(`billing_links`, links)
  app.saveNoValidate(userRec.ignoreUnchangedFields(true))
  return true
}

/**
 * The account a checkout email belongs to: the account with that email, else the one account that lists it as an
 * alternate Lemon Squeezy email. Throws when several accounts list it (a person has to decide); undefined when none.
 */
export const findUserByCheckoutEmail = (app: core.App, email: string): core.Record | undefined => {
  for (const candidate of [...new Set([email, lc(email)])]) {
    try {
      return app.findFirstRecordByData(`users`, `email`, candidate)
    } catch {}
  }
  const alternates = findUsersByAlternateLsEmail(app, email)
  if (alternates.length > 1) {
    throw new Error(`Checkout email ${email} is an alternate email on ${alternates.length} accounts`)
  }
  return alternates[0]
}

/** Accounts that list `email` as an alternate Lemon Squeezy email (not their account email). */
export const findUsersByAlternateLsEmail = (app: core.App, email: string): core.Record[] => {
  const em = lc(email)
  if (!em) return []
  return app
    .findRecordsByFilter(`users`, `billing_links ~ {:em}`, ``, 0, 0, { em })
    .filter((r): r is core.Record => !!r)
    .filter((r) => lc(r.getString(`email`)) !== em && lsEmailsFor(r).includes(em))
}

export const syncUserFromLemonSqueezy = (app: core.App, userRec: core.Record, dryRun = false) => {
  const report: LsSyncReport = { subscriptions: 0, orders: 0, heldElsewhere: [], unknown: [] }
  const items: { item: BillingItem; providerData: any }[] = []

  for (const email of lsEmailsFor(userRec)) {
    for (const sub of lsSubscriptionsByEmail(email)) {
      const item = billingItemFromLsSubscription(sub)
      if (!item) {
        report.unknown.push(`subscription:${sub.id}:${(sub.attributes as any)?.variant_name || '?'}`)
        continue
      }
      items.push({ item, providerData: sub.attributes })
      report.subscriptions++
    }

    for (const order of lsOrdersByEmail(email)) {
      const item = billingItemFromLsOrder(order)
      if (!item) continue // recurring orders are covered by their subscription
      items.push({ item, providerData: order.attributes })
      report.orders++
    }
  }

  // Email finds purchases; it never takes one off the account that holds it (that account may be the buyer's main
  // account, with this email as an alternate).
  const mine = items.filter(({ item }) => {
    const held = findBillingItemRecord(app, item)
    if (held && held.getString(`user`) !== userRec.id) {
      report.heldElsewhere.push(`${item.kind}:${item.external_id}`)
      return false
    }
    return true
  })
  if (!dryRun) {
    for (const { item, providerData } of mine) {
      upsertBillingItem(app, userRec.id, item, { providerData })
    }
  }
  return { report, items: mine.map((i) => i.item) }
}

const userEntitlementFields = (userRec: core.Record) => ({
  subscription: userRec.getString(`subscription`),
  subscription_interval: userRec.getString(`subscription_interval`),
  subscription_quantity: userRec.getInt(`subscription_quantity`),
  product_sku: userRec.getString(`product_sku`),
  subscription_status: userRec.getString(`subscription_status`),
})

/**
 * Make sure a user with a non-LS plan (founder / legacy / grandfathered hacker) has their own baseline row. Also
 * re-keys a row left by the pre-fix bug, where every user shared one `baseline:<sku>` row. Returns true if a row was
 * written.
 */
export const ensureBaseline = (
  app: core.App,
  userRec: core.Record,
  records = loadBillingItemRecords(app, userRec.id)
) => {
  const own = records.find((r) => r.getString(`kind`) === `manual` && isBaselineExternalId(r.getString(`external_id`)))
  if (own) {
    if (own.getString(`external_id`) !== baselineExternalId(userRec.id)) {
      own.set(`external_id`, baselineExternalId(userRec.id))
      app.save(own)
    }
    return false
  }
  const baseline = baselineItemFromUser(userEntitlementFields(userRec), userRec.id)
  if (!baseline) return false
  upsertBillingItem(app, userRec.id, baseline, { note: `Pre-billing_items entitlement snapshot` })
  return true
}

/**
 * Before applying an LS event: keep the user's non-LS baseline, and the first time we see them pull their existing LS
 * purchases, so the event adds to — rather than replaces — what they have.
 */
export const ensureUserBootstrapped = (app: core.App, userRec: core.Record) => {
  const records = loadBillingItemRecords(app, userRec.id)
  ensureBaseline(app, userRec, records)
  if (records.some((r) => r.getString(`provider`) === `lemonsqueezy`)) return false
  syncUserFromLemonSqueezy(app, userRec)
  return true
}

const applyEntitlement = (userRec: core.Record, e: ReconciledEntitlement) => {
  userRec.set(`subscription`, e.subscription)
  userRec.set(`subscription_interval`, e.subscription_interval)
  userRec.set(`subscription_quantity`, e.subscription_quantity)
  userRec.set(`product_sku`, e.product_sku)
  userRec.set(`subscription_status`, e.subscription_status)
}

/**
 * Recompute the user's entitlement from all their items (`billing_items` and Billing's `_billing_items`) and save it.
 * The Go side (mothership_billing.go) does the same when Billing writes an item. The user is loaded again in a
 * transaction, so a change saved since the caller loaded `userRec` (a suspension, a setting, another recount) stays.
 * `userRec` itself is not updated: save it afterwards only with `ignoreUnchangedFields(true)`.
 */
export const reconcileUser = (app: core.App, userRec: core.Record) => {
  let before = 0
  let entitlement!: ReconciledEntitlement
  app.runInTransaction((tx) => {
    const user = tx.findRecordById(`users`, userRec.id)
    const items = endReplacedItems(
      [...loadBillingItems(tx, user.id), ...loadBillingV1Items(tx, user.id)],
      loadLsReplacements(tx, user.id)
    )
    before = user.getInt(`subscription_quantity`)
    entitlement = reconcileEntitlement(items, new Date())
    applyEntitlement(user, entitlement)
    // Lemon Squeezy wins while an account has any: its subscriptions still renew there until they migrate.
    if (items.some((i) => i.provider === `lemonsqueezy`)) {
      user.set(`billing_provider`, `lemonsqueezy`)
    } else if (items.some((i) => i.provider === `stripe`)) {
      user.set(`billing_provider`, `stripe`)
    }
    // Only billing fields change here; skip full-record validation so a legacy row with e.g. an invalid email
    // can still have its entitlement corrected.
    tx.saveNoValidate(user)
  })
  return { before, after: entitlement.subscription_quantity, entitlement }
}
