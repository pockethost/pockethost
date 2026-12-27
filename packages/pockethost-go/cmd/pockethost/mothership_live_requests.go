package main

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"github.com/pockethost/pockethost/packages/pockethost-go/live"
)

// Live request samples (edge/live.go): the heartbeat answer tells each edge whether a superuser has the Live page
// open (subscribed to liveRequestsTopic) or anyone has the public activity stream open (mothership_activity.go), and
// while someone does, POST /api/edge/live relays each edge's batch to the
// subscribers as it arrives. Nothing is stored.

const liveBatchMax = 256 << 10

// liveRequestsTopic carries the batches, for superusers, to the `live` admin add-on. Superdash's map has edge.traffic/v1.
const liveRequestsTopic = "mothership/live/requests"

func registerLiveRequests(app core.App) { live.NewTopic(app, liveRequestsTopic) } // only superusers may subscribe

// liveWatch caches whether anyone subscribes to the requests topic, so heartbeats (every 10 s from every edge) don't
// each walk every realtime client.
var liveWatch struct {
	mu      sync.Mutex
	at      time.Time
	watched bool
}

func liveRequestsWatched(app core.App) bool {
	liveWatch.mu.Lock()
	defer liveWatch.mu.Unlock()
	if time.Since(liveWatch.at) < 2*time.Second {
		return liveWatch.watched
	}
	liveWatch.at, liveWatch.watched = time.Now(), activity.watched()
	for _, c := range app.SubscriptionsBroker().Clients() {
		if c.HasSubscription(liveRequestsTopic) {
			liveWatch.watched = true
			break
		}
	}
	return liveWatch.watched
}

// handleEdgeLive is POST /api/edge/live: one edge's batch of live request samples, sent on to the Live page.
func handleEdgeLive(re *core.RequestEvent) error {
	body, err := io.ReadAll(io.LimitReader(re.Request.Body, liveBatchMax+1))
	if err != nil {
		return apis.NewBadRequestError("Invalid body.", err)
	}
	if len(body) > liveBatchMax {
		return apis.NewApiError(http.StatusRequestEntityTooLarge, "Batch too large.", nil)
	}
	var batch struct {
		EdgeID string         `json:"edge_id"`
		Total  int            `json:"total"`
		Routes map[string]int `json:"routes"`
	}
	if err := json.Unmarshal(body, &batch); err != nil || batch.EdgeID == "" {
		return apis.NewBadRequestError("edge_id is required", err)
	}
	activity.batch(batch.EdgeID, batch.Total, batch.Routes)
	// Send waits for the subscriber's stream to take the message (or for it to go away), so a slow admin tab must not
	// hold the edge's request open.
	for _, c := range re.App.SubscriptionsBroker().Clients() {
		if c.HasSubscription(liveRequestsTopic) {
			go c.Send(subscriptions.Message{Name: liveRequestsTopic, Data: body})
		}
	}
	return re.NoContent(http.StatusNoContent)
}
