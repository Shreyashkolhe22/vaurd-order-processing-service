package models

import "time"

// Item represents a single line item in an order.
type Item struct {
	ItemID string `json:"itemId"`
	Qty    int    `json:"qty"`
}

// Order is the current, latest-known state of one order.
// This is what the List Orders API returns.
type Order struct {
	OrderID      string    `json:"orderId"`
	CustomerID   string    `json:"customerId"`
	RestaurantID string    `json:"restaurantId"`
	Items        []Item    `json:"items"`
	Status       string    `json:"status"`
	LastUpdated  time.Time `json:"lastUpdated"`
}

// Valid order statuses, in their normal forward progression.
const (
	StatusReceived  = "Received"
	StatusPreparing = "Preparing"
	StatusComplete  = "Complete"
	StatusCancelled = "Cancelled"
)

// ValidStatuses is used to reject garbage status values.
var ValidStatuses = map[string]bool{
	StatusReceived:  true,
	StatusPreparing: true,
	StatusComplete:  true,
	StatusCancelled: true,
}

// allowedTransitions defines which status transitions are legal.
// Terminal states (Complete, Cancelled) cannot move to anything else.
var allowedTransitions = map[string]map[string]bool{
	StatusReceived:  {StatusPreparing: true, StatusCancelled: true},
	StatusPreparing: {StatusComplete: true, StatusCancelled: true},
	StatusComplete:  {},
	StatusCancelled: {},
}

// IsValidTransition reports whether moving from `from` to `to` is allowed.
// If `from` is empty (order doesn't exist yet / has no status yet), any
// valid status is accepted as the starting point.
func IsValidTransition(from, to string) bool {
	if !ValidStatuses[to] {
		return false
	}
	if from == "" {
		return true
	}
	if from == to {
		// Same status re-applied (e.g. duplicate event) — harmless no-op.
		return true
	}
	next, ok := allowedTransitions[from]
	if !ok {
		return true // unknown "from" (e.g. placeholder row) — allow it
	}
	return next[to]
}
