// Package live is what the mothership's live dashboard pages share. A page is an extension of its own with its folder in
// Superdash (superdash.pages/v1): Platform and Stats are in the folders below, and the Fleet item in the sidebar has a
// tab for each extension that names it. An extension has a [Topic] for each value it keeps, sends it when it changes,
// and its page follows it with live.follow of superdash/live.js.
//
// The folder at /_/live has no page. It serves live.js, and token.ts, which gives a signed-in superuser a token for
// PocketBase's API for a minute at a time: Superdash keeps the sign-in in a cookie that scripts can't read and the API
// ignores.
package live

import (
	"embed"
	"encoding/json"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	superdashv1 "pocketone.dev/ext/contracts/superdash/pages/v1"
	"pocketone.dev/ext/extkit"
)

// Name is the extension's name, and its folder's address under /_/.
const Name = "live"

//go:embed all:superdash
var superdashFiles embed.FS

// Extension serves the files the live pages share.
type Extension struct{}

// Name implements [extkit.Extension].
func (Extension) Name() string { return Name }

// Contracts implements [extkit.Declarer].
func (Extension) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("superdash.pages/v1")}
}

// Register implements [extkit.Extension].
func (Extension) Register(app core.App, _ extkit.Config) error {
	superdashv1.Contract.Provide(app, superdashv1.Folder(Name, superdashFiles, "superdash"))
	return nil
}

// Topic is a value that superusers follow over PocketBase's realtime API. Whoever subscribes gets the last one sent, and
// then each new one.
type Topic struct {
	app  core.App
	name string

	mu              sync.Mutex
	last            []byte
	unsent, sending bool
}

// NewTopic adds the topic called name to app. Subscribing to it as anyone but a superuser is refused.
func NewTopic(app core.App, name string) *Topic {
	t := &Topic{app: app, name: name}
	app.OnRealtimeSubscribeRequest().BindFunc(func(e *core.RealtimeSubscribeRequestEvent) error {
		if !slices.Contains(e.Subscriptions, name) {
			return e.Next()
		}
		if !e.HasSuperuserAuth() {
			return apis.NewForbiddenError("Superuser required for "+name, nil)
		}
		if err := e.Next(); err != nil {
			return err
		}
		t.mu.Lock()
		last := t.last
		t.mu.Unlock()
		if last != nil {
			e.Client.Send(subscriptions.Message{Name: name, Data: last})
		}
		return nil
	})
	return t
}

// Send sends v, as JSON, to everyone who follows the topic. It doesn't wait for them: while a slow browser takes one
// value, newer ones replace each other, and the newest is sent next.
func (t *Topic) Send(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.last, t.unsent = data, true
	if !t.sending {
		t.sending = true
		go t.send()
	}
	return nil
}

func (t *Topic) send() {
	for {
		t.mu.Lock()
		if !t.unsent {
			t.sending = false
			t.mu.Unlock()
			return
		}
		t.unsent = false
		data := t.last
		t.mu.Unlock()
		for _, c := range t.app.SubscriptionsBroker().Clients() {
			if c.HasSubscription(t.name) {
				c.Send(subscriptions.Message{Name: t.name, Data: data})
			}
		}
	}
}

// Now is the time as the topics write it.
func Now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
