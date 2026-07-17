package events

import "time"

// Event types (also used as NATS subjects).
const (
	TypeOrderCreate        = "order.create"
	TypeOrderUpdateStatus  = "order.update.status"
	TypeOrderUpdateItems   = "order.update.items"
)

// Envelope wraps every event. `EventID` is what makes duplicate/replayed
// events detectable. `Timestamp` is what makes out-of-order events
// resolvable (we trust event time, not arrival time).
type Envelope struct {
	EventID   string    `json:"eventId"`
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Payload   Payload   `json:"payload"`
}

// Item mirrors the { itemId, qty } shape from the spec.
type Item struct {
	ItemID string `json:"itemId"`
	Qty    int    `json:"qty"`
}

// Payload is a union of all three possible event bodies. Only the
// fields relevant to Envelope.Type will be populated.
type Payload struct {
	// order.create
	CustomerID   string `json:"customerId,omitempty"`
	RestaurantID string `json:"restaurantId,omitempty"`
	Items        []Item `json:"items,omitempty"`

	// order.update.status / order.update.items also need this
	OrderID string `json:"orderId,omitempty"`

	// order.update.status
	Status string `json:"status,omitempty"`
}
