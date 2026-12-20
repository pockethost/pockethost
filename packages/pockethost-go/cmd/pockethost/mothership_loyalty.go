package main

import (
	"fmt"
	"math"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The loyalty bonus, ported from common/billing/loyalty.ts (schedule, chain, upfront plans, exclusions) and
// loyaltyStore.ts syncLoyalty (the one `loyalty` row in bonus_grants). Both read billing_items and Billing's
// _billing_items with the same rules, so the JS (after a Lemon Squeezy event) and this (after a Billing item changes)
// leave the same grant. Rules: pocketbrain plans/loyalty-bonus-instances-plan.md.

const (
	loyaltyMaxBonus      = 5
	loyaltyComebackDays  = 30
	loyaltyDay           = 24 * time.Hour
	loyaltyPaymentSlack  = 15 * loyaltyDay // a paid period counts the chain month nearest its start
	loyaltyGrants        = "bonus_grants"
	loyaltyRefTimeLayout = "2006-01-02T15:04:05.000Z" // JS toISOString, so refs match the JS ones
)

// Lifetime and annual get their bonus up front while active (the full lifetime 10, Hacker LTD and annual 5; Ben,
// 2026-12-20); monthly plans earn it on the chain, capped at loyaltyMaxBonus.
var (
	loyaltyUpfrontBonus = map[string]int{"hosting.slot.lifetime": 10, "hosting.slot.lifetime.hacker": 5,
		"hosting.slot.recurring.year": 5}
	loyaltyMonthlySKUs = map[string]bool{"hosting.slot.recurring.month": true,
		"hosting.slot.recurring.month.legacy": true}
)

// Message templates (loyalty.ts LOYALTY_TEMPLATES).
const (
	loyaltyTplWelcome         = "bonus_welcome"
	loyaltyTplWelcomeAnnual   = "bonus_welcome_annual"
	loyaltyTplWelcomeLifetime = "bonus_welcome_lifetime"
)

// bonusForRenewals: 0, then 1 at month 1, +1 every 3rd month after, capped at 5.
func bonusForRenewals(months int) int {
	if months < 1 {
		return 0
	}
	return min(loyaltyMaxBonus, 1+(months-1)/3)
}

// nextBonusAtRenewal is the chain month that earns the next bonus; false at the cap.
func nextBonusAtRenewal(months int) (int, bool) {
	b := bonusForRenewals(months)
	if b >= loyaltyMaxBonus {
		return 0, false
	}
	if b == 0 {
		return 1, true
	}
	return 1 + b*3, true
}

type loyaltyResult struct {
	Bonus      int
	Basis      string // upfront, renewals, excluded, none
	Renewals   int
	ChainStart time.Time // zero without an active chain
}

// loyaltyPaid: a paid purchase (Lemon Squeezy, Stripe, any Billing processor), never a manual or baseline row.
func loyaltyPaid(i billingItem) bool { return i.Provider != "manual" && i.Quantity > 0 }

// wholeMonthsBetween counts whole calendar months from a to b (UTC); months overflow like JS setUTCMonth.
func wholeMonthsBetween(a, b time.Time) int {
	a, b = a.UTC(), b.UTC()
	m := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if a.AddDate(0, m, 0).After(b) {
		m--
	}
	return max(0, m)
}

// loyaltyChainStart is the effective start (first start plus gap days) of the account's chain of paid monthly,
// annual and lifetime items, when it's still active at now.
func loyaltyChainStart(items []billingItem, now time.Time) (time.Time, bool) {
	type span struct{ start, end int64 } // unix ms; end math.MaxInt64 while active
	var spans []span
	for _, i := range items {
		if !loyaltyPaid(i) || !(loyaltyMonthlySKUs[i.SKU] || loyaltyUpfrontBonus[i.SKU] > 0) || i.StartsAt.IsZero() {
			continue
		}
		s := span{start: i.StartsAt.UnixMilli()}
		switch {
		case billingItemActive(i, now):
			s.end = math.MaxInt64
		case !i.EndsAt.IsZero():
			s.end = i.EndsAt.UnixMilli()
		default:
			s.end = s.start
		}
		spans = append(spans, s)
	}
	sort.SliceStable(spans, func(a, b int) bool { return spans[a].start < spans[b].start })

	comeback := int64(loyaltyComebackDays * loyaltyDay / time.Millisecond)
	var chainStart, chainEnd, gap int64
	started := false
	for _, s := range spans {
		if !started || (chainEnd != math.MaxInt64 && s.start > chainEnd+comeback) {
			chainStart, gap, started = s.start, 0, true
		} else if s.start > chainEnd {
			gap += s.start - chainEnd
		}
		chainEnd = max(chainEnd, s.end)
	}
	if !started || chainEnd < now.UnixMilli() {
		return time.Time{}, false
	}
	return time.UnixMilli(chainStart + gap).UTC(), true
}

// loyaltyBonus is the account's bonus; paidInstances is its paid count (users.subscription_quantity).
func loyaltyBonus(items []billingItem, now time.Time, paidInstances int) loyaltyResult {
	if paidInstances > loyaltyMaxBonus {
		return loyaltyResult{Basis: "excluded"}
	}
	r := loyaltyResult{Basis: "none"}
	if start, ok := loyaltyChainStart(items, now); ok {
		// renewals paid so far: chain months up to the latest paid period, to the nearest month (the billing day
		// drifts from the chain's start day); without a renewal date, months up to now, a day early
		upTo := now.Add(loyaltyDay)
		if paid, ok := lastPaidPeriodStart(items, now); ok {
			if paid.After(now) {
				paid = now
			}
			upTo = paid.Add(loyaltyPaymentSlack)
		}
		r.ChainStart, r.Renewals = start, wholeMonthsBetween(start, upTo)
	}
	upfront := 0
	for _, i := range items {
		if loyaltyPaid(i) && billingItemActive(i, now) {
			upfront = max(upfront, loyaltyUpfrontBonus[i.SKU])
		}
	}
	if upfront > 0 {
		r.Bonus, r.Basis = upfront, "upfront"
		return r
	}
	if r.Bonus = bonusForRenewals(r.Renewals); r.Bonus > 0 {
		r.Basis = "renewals"
	}
	return r
}

// lastPaidPeriodStart is loyalty.ts lastPaidPeriodStart: over the active monthly subscriptions, the next renewal (or
// the end, once cancelled) minus a month; false when none says when it renews. Only a payment moves it, so other
// events never raise the bonus (Ben, 2026-12-20).
func lastPaidPeriodStart(items []billingItem, now time.Time) (time.Time, bool) {
	var best time.Time
	for _, i := range items {
		if !loyaltyPaid(i) || !loyaltyMonthlySKUs[i.SKU] || !billingItemActive(i, now) {
			continue
		}
		next := i.RenewsAt
		if next.IsZero() {
			next = i.EndsAt
		}
		if next.IsZero() {
			continue
		}
		if start := next.AddDate(0, -1, 0); start.After(best) {
			best = start
		}
	}
	return best, !best.IsZero()
}

// loyaltyNote is the grant note customers see in the dashboard tooltip.
func loyaltyNote(r loyaltyResult) string {
	if r.Basis == "upfront" {
		return fmt.Sprintf("Loyalty bonus: %d instances with your annual or lifetime plan", r.Bonus)
	}
	s := "s"
	if r.Renewals == 1 {
		s = ""
	}
	return fmt.Sprintf("Loyalty bonus: %d month%s subscribed", r.Renewals, s)
}

func formatShortDate(t time.Time) string { return t.UTC().Format("Jan 2, 2006") }

type loyaltyEmail struct {
	Template string
	Ref      string
	Vars     map[string]any
}

func loyaltyEmailVars(r loyaltyResult) map[string]any {
	at, more := nextBonusAtRenewal(r.Renewals)
	date := ""
	if !r.ChainStart.IsZero() && more {
		date = formatShortDate(r.ChainStart.AddDate(0, at, 0))
	}
	next := "Soon"
	switch {
	case !more:
		next = "You're at the max"
	case date != "":
		next = "On your " + date + " renewal"
	}
	top := loyaltyMaxBonus
	if r.Basis == "upfront" {
		top = r.Bonus
	}
	return map[string]any{"current": fmt.Sprint(r.Bonus), "max": fmt.Sprint(top), "date": date,
		"next": next}
}

// loyaltyPurchaseEmail is the email on a new purchase (loyaltyPurchaseEmail in loyalty.ts): annual and lifetime get
// their own welcome; a monthly that starts a new chain gets the welcome with its first bonus date; nil otherwise.
func loyaltyPurchaseEmail(r loyaltyResult, sku, ref string) *loyaltyEmail {
	switch {
	case r.Basis == "excluded":
		return nil
	case sku == "hosting.slot.lifetime" || sku == "hosting.slot.lifetime.hacker":
		return &loyaltyEmail{loyaltyTplWelcomeLifetime, ref, loyaltyEmailVars(r)}
	case sku == "hosting.slot.recurring.year":
		return &loyaltyEmail{loyaltyTplWelcomeAnnual, ref, loyaltyEmailVars(r)}
	case !loyaltyMonthlySKUs[sku] || r.Basis == "upfront" || r.Renewals > 0 || r.ChainStart.IsZero():
		return nil
	}
	return &loyaltyEmail{loyaltyTplWelcome, "chain:" + r.ChainStart.Format(loyaltyRefTimeLayout) + ":0",
		loyaltyEmailVars(r)}
}

// syncLoyalty recomputes the user's bonus from both billing tables and keeps their one `loyalty` grant in line
// (amount = bonus, removed at 0); bonus_grants' hooks then recompute users.bonus_instances. Returns the result and
// the amount before.
func syncLoyalty(app core.App, userID string, now time.Time) (loyaltyResult, int, error) {
	items, err := loadAllBillingItems(app, userID)
	if err != nil {
		return loyaltyResult{}, 0, err
	}
	r := loyaltyBonus(items, now, reconcileEntitlement(items, now).Quantity)
	grant, _ := app.FindFirstRecordByFilter(loyaltyGrants, "user = {:u} && source = 'loyalty'", dbx.Params{"u": userID})
	before := 0
	if grant != nil {
		before = grant.GetInt("amount")
	}
	note := loyaltyNote(r)
	if r.Bonus == before && (r.Bonus == 0 || grant.GetString("note") == note) {
		return r, before, nil
	}
	if r.Bonus == 0 {
		return r, before, app.Delete(grant)
	}
	if grant == nil {
		col, err := app.FindCachedCollectionByNameOrId(loyaltyGrants)
		if err != nil {
			return r, before, err
		}
		grant = core.NewRecord(col)
	}
	grant.Set("user", userID)
	grant.Set("source", "loyalty")
	grant.Set("amount", r.Bonus)
	grant.Set("note", note)
	return r, before, app.Save(grant)
}

// loyaltyRenewalEmail is loyalty.ts loyaltyRenewalEmail: after a paid renewal, only for the chain month that earned a
// bonus; nothing at the cap or for annual and lifetime plans. One per chain month (the ref matches the JS one).
func loyaltyRenewalEmail(r loyaltyResult) *loyaltyEmail {
	if r.Basis != "renewals" || r.ChainStart.IsZero() || r.Renewals < 1 {
		return nil
	}
	if bonusForRenewals(r.Renewals) <= bonusForRenewals(r.Renewals-1) {
		return nil
	}
	tpl := "bonus_earned"
	if r.Bonus == 1 {
		tpl = "bonus_first_earned"
	}
	ref := fmt.Sprintf("chain:%s:%d", r.ChainStart.UTC().Format(loyaltyRefTimeLayout), r.Renewals)
	return &loyaltyEmail{tpl, ref, loyaltyEmailVars(r)}
}

// sendLoyaltyEarnedEmail sends the "bonus earned" email when a payment raised the monthly bonus.
func sendLoyaltyEarnedEmail(app core.App, userID string, r loyaltyResult, before int) error {
	if r.Bonus <= before {
		return nil
	}
	if m := loyaltyRenewalEmail(r); m != nil {
		return sendLoyaltyEmail(app, userID, m)
	}
	return nil
}
