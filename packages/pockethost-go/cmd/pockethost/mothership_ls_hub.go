package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
)

// Lemon Squeezy's Migration Hub moves card subscriptions to Stripe by itself: it creates each Stripe subscription
// (under a Stripe customer it copied, on a price of its own, with none of our checkout metadata) and cancels the Lemon
// Squeezy one. Billing can't place such a subscription, so it raises OnUnmatched; this finds the Lemon Squeezy
// subscription it replaces and names that subscription's user and SKU. The link goes in the item's note
// (lsHubNotePrefix + the Lemon Squeezy id), which lsReplacements reads like a PayPal move's metadata, so the old row
// stops counting from the Stripe subscription's start, the loyalty chain runs on, and the Lemon Squeezy cancel is quiet.

// lsHubNotePrefix starts the note of a Billing item that replaces a Lemon Squeezy subscription moved by the Hub.
const lsHubNotePrefix = lsMoveKey + "="

// lsHubMovedFrom is the Lemon Squeezy subscription a Billing item's note says it replaces, or "".
func lsHubMovedFrom(note string) string {
	if !strings.HasPrefix(note, lsHubNotePrefix) {
		return ""
	}
	id, _, _ := strings.Cut(strings.TrimPrefix(note, lsHubNotePrefix), " ")
	return id
}

func registerLSHubMoves(app core.App) {
	billingv1.OnUnmatched(app).BindFunc(func(e *billingv1.UnmatchedEvent) error {
		if e.Processor == "stripe" && e.Kind == billingv1.KindSubscription && e.Owner == "" {
			row, why, err := lsHubMatch(e.App, e.Metadata, e.Email, stripePeriodEnd(e.Raw))
			if err != nil {
				return err
			}
			if row == nil {
				e.App.Logger().Warn("billing: a Stripe subscription with no owner matches no Lemon Squeezy subscription",
					"subscription", e.ID, "customer", e.Customer, "email", e.Email, "why", why)
				return e.Next()
			}
			users, err := e.App.FindCachedCollectionByNameOrId("users")
			if err != nil {
				return err
			}
			e.OwnerCollection, e.Owner = users.Id, row.GetString("user")
			if e.SKU == "" {
				e.SKU = row.GetString("sku")
			}
			e.Note = lsHubNotePrefix + row.GetString("external_id") + " (Lemon Squeezy Migration Hub)"
			e.App.Logger().Info("billing: a Lemon Squeezy subscription moved by the Hub", "subscription", e.ID,
				"ls_subscription", row.GetString("external_id"), "user", e.Owner, "sku", e.SKU, "matched_by", why)
		}
		return e.Next()
	})
}

// lsHubMatch finds the Lemon Squeezy card subscription a Hub-made Stripe subscription replaces: one whose id is a
// metadata value, else the one live subscription with the customer's email whose renewal is the Stripe period's end
// (the Hub keeps the renewal date), else the only live one with that email. nil when none or several fit.
func lsHubMatch(app core.App, metadata map[string]string, email string, periodEnd time.Time) (*core.Record, string, error) {
	for _, v := range metadata {
		if v == "" {
			continue
		}
		row, err := app.FindFirstRecordByFilter("billing_items",
			"provider = 'lemonsqueezy' && kind = 'subscription' && external_id = {:id}", dbx.Params{"id": v})
		if err == nil {
			return row, "metadata", nil
		}
	}
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, "no email", nil
	}
	rows, err := app.FindRecordsByFilter("billing_items", "provider = 'lemonsqueezy' && kind = 'subscription'", "", 0, 0,
		dbx.Params{})
	if err != nil {
		return nil, "", err
	}
	var live []*core.Record
	replacedFor := map[string]map[string]time.Time{}
	for _, r := range rows {
		d := readLSData(r)
		if d.PaymentProcessor == "paypal" || !lsHubStatuses[d.Status] {
			continue
		}
		if !strings.EqualFold(lsRowEmail(r), email) && !strings.EqualFold(userEmail(app, r.GetString("user")), email) {
			continue
		}
		uid := r.GetString("user")
		if _, ok := replacedFor[uid]; !ok {
			if replacedFor[uid], err = lsReplacements(app, uid); err != nil {
				return nil, "", err
			}
		}
		if _, done := replacedFor[uid][r.GetString("external_id")]; done {
			continue
		}
		live = append(live, r)
	}
	if len(live) == 0 {
		return nil, "no live Lemon Squeezy card subscription with that email", nil
	}
	if !periodEnd.IsZero() {
		var same []*core.Record
		for _, r := range live {
			if renews := lsRenewsAt(r); !renews.IsZero() && absDuration(renews.Sub(periodEnd)) < 36*time.Hour {
				same = append(same, r)
			}
		}
		if len(same) == 1 {
			return same[0], "email and renewal date", nil
		}
		if len(same) > 1 {
			return nil, fmt.Sprintf("%d subscriptions with that email renew that day", len(same)), nil
		}
	}
	if len(live) == 1 {
		return live[0], "email", nil
	}
	return nil, fmt.Sprintf("%d live subscriptions with that email, none renewing on the Stripe period's end", len(live)), nil
}

// lsHubStatuses are the Lemon Squeezy statuses of a subscription the Hub may move: live ones, plus cancelled, since
// the Hub cancels the Lemon Squeezy subscription as it moves it and that webhook may come first.
var lsHubStatuses = map[string]bool{"active": true, "past_due": true, "unpaid": true, "suspended": true,
	"on_trial": true, "cancelled": true}

func lsRowEmail(r *core.Record) string {
	var d struct {
		UserEmail string `json:"user_email"`
	}
	_ = json.Unmarshal([]byte(r.GetString("provider_data")), &d)
	return d.UserEmail
}

func userEmail(app core.App, id string) string {
	u, err := app.FindRecordById("users", id)
	if err != nil {
		return ""
	}
	return u.Email()
}

func lsRenewsAt(r *core.Record) time.Time {
	if t := r.GetDateTime("renews_at").Time(); !t.IsZero() {
		return t
	}
	t, _ := time.Parse(time.RFC3339Nano, readLSData(r).RenewsAt)
	return t
}

// stripePeriodEnd is when a Stripe subscription's current period ends: its first item's (API 2025 and later), else
// the subscription's own.
func stripePeriodEnd(raw json.RawMessage) time.Time {
	var s struct {
		CurrentPeriodEnd int64 `json:"current_period_end"`
		Items            struct {
			Data []struct {
				CurrentPeriodEnd int64 `json:"current_period_end"`
			} `json:"data"`
		} `json:"items"`
	}
	if json.Unmarshal(raw, &s) != nil {
		return time.Time{}
	}
	end := s.CurrentPeriodEnd
	if len(s.Items.Data) > 0 && s.Items.Data[0].CurrentPeriodEnd > 0 {
		end = s.Items.Data[0].CurrentPeriodEnd
	}
	if end == 0 {
		return time.Time{}
	}
	return time.Unix(end, 0).UTC()
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
