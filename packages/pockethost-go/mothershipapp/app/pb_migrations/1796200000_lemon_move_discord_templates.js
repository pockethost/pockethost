/// <reference path="../pb_data/types.d.ts" />
// Discord lines for a Lemon Squeezy PayPal subscription moved to Stripe: posted in place of the cancel line, and a
// warning when a moved subscription was resumed in Lemon Squeezy and had to be cancelled again.
const TEMPLATES = {
  lemon_move_discord: 'someone moved {$PRODUCT_NAME} - {$VARIANT_NAME} from PayPal to Stripe',
  lemon_move_recancel_discord:
    ':warning: a PayPal subscription moved to Stripe was resumed in Lemon Squeezy; cancelled it again - {$PRODUCT_NAME} - {$VARIANT_NAME}',
}

migrate(
  (app) => {
    const collection = app.findCollectionByNameOrId('message_templates')
    for (const [slug, subject] of Object.entries(TEMPLATES)) {
      let record
      try {
        record = app.findFirstRecordByData('message_templates', 'slug', slug)
        record.set('subject', subject)
      } catch {
        record = new Record(collection, { slug, subject })
      }
      app.save(record)
    }
  },
  (app) => {
    for (const slug of Object.keys(TEMPLATES)) {
      try {
        app.delete(app.findFirstRecordByData('message_templates', 'slug', slug))
      } catch {
        // already removed
      }
    }
  }
)
