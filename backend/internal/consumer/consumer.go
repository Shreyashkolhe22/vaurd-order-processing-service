package consumer

import (
	"encoding/json"
	"log"

	"github.com/nats-io/nats.go"
	"github.com/shreyash/vaurd-assignment/internal/db"
	"github.com/shreyash/vaurd-assignment/internal/events"
)

// Subject is the single NATS subject all order events are published to.
// (A single subject keeps ordering simpler: NATS core delivers messages
// on one subject to one subscriber in the order they were published.)
const Subject = "orders.events"

// QueueGroup lets you scale to multiple backend instances later —
// NATS will load-balance messages across all subscribers in the same
// queue group instead of delivering to all of them.
const QueueGroup = "orders-backend"

func Start(nc *nats.Conn, store *db.Store) error {
	_, err := nc.QueueSubscribe(Subject, QueueGroup, func(msg *nats.Msg) {
		handleMessage(msg, store)
	})
	if err != nil {
		return err
	}
	log.Printf("consumer: subscribed to %q (queue group %q)", Subject, QueueGroup)
	return nil
}

func handleMessage(msg *nats.Msg, store *db.Store) {
	var env events.Envelope
	if err := json.Unmarshal(msg.Data, &env); err != nil {
		log.Printf("consumer: bad message, dropping: %v", err)
		return
	}

	// Idempotency guard: if we've already processed this exact event_id,
	// skip it entirely. Covers exact duplicates / at-least-once redelivery.
	dup, err := store.AlreadyProcessed(env.EventID)
	if err != nil {
		log.Printf("consumer: dedup check failed for %s: %v", env.EventID, err)
		return
	}
	if dup {
		log.Printf("consumer: skipping duplicate event %s", env.EventID)
		return
	}

	switch env.Type {
	case events.TypeOrderCreate:
		// Note: order.create doesn't carry an orderId in the spec's
		// payload table — the service is expected to generate it. Since
		// our generator must reference the SAME id in later updates, our
		// generator embeds a client-generated id in payload.orderId too.
		// See DESIGN.md for the "who generates orderId" reasoning.
		if err := store.ApplyCreate(env.Payload.OrderID, env.Payload, env.Timestamp); err != nil {
			log.Printf("consumer: create failed for %s: %v", env.Payload.OrderID, err)
		}

	case events.TypeOrderUpdateStatus:
		applied, err := store.ApplyStatusUpdate(env.Payload.OrderID, env.Payload.Status, env.Timestamp)
		if err != nil {
			log.Printf("consumer: status update failed for %s: %v", env.Payload.OrderID, err)
		} else if !applied {
			log.Printf("consumer: status update for %s ignored (stale, duplicate, or invalid transition)", env.Payload.OrderID)
		}

	case events.TypeOrderUpdateItems:
		if err := store.ApplyItemsUpdate(env.Payload.OrderID, env.Payload.Items, env.Timestamp); err != nil {
			log.Printf("consumer: items update failed for %s: %v", env.Payload.OrderID, err)
		}

	default:
		log.Printf("consumer: unknown event type %q, dropping", env.Type)
	}
}
