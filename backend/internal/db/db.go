package db

import (
	"database/sql"
	"encoding/json"
	"time"

	_ "github.com/lib/pq"
	"github.com/shreyash/vaurd-assignment/internal/events"
	"github.com/shreyash/vaurd-assignment/internal/models"
)

type Store struct {
	db *sql.DB
}

func New(connStr string) (*Store, error) {
	conn, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, err
	}
	if err := conn.Ping(); err != nil {
		return nil, err
	}
	return &Store{db: conn}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// AlreadyProcessed inserts the event_id into the dedup table.
// Returns true if it was ALREADY there (i.e. this event is a duplicate
// and should be skipped), false if this is the first time we've seen it.
func (s *Store) AlreadyProcessed(eventID string) (bool, error) {
	res, err := s.db.Exec(
		`INSERT INTO processed_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`,
		eventID,
	)
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	// rows == 0 means the insert hit the ON CONFLICT branch -> duplicate.
	return rows == 0, nil
}

// ApplyCreate upserts an order's core fields (customer/restaurant/items).
// Uses last-write-wins: only applies if this event is newer than whatever
// core-field event we last applied. Works whether or not a placeholder
// row already exists (out-of-order updates arriving before create).
func (s *Store) ApplyCreate(orderID string, p events.Payload, ts time.Time) error {
	itemsJSON, err := json.Marshal(toModelItems(p.Items))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO orders (order_id, customer_id, restaurant_id, items, is_created, last_core_event_ts, updated_at)
		VALUES ($1, $2, $3, $4, TRUE, $5, now())
		ON CONFLICT (order_id) DO UPDATE SET
			customer_id = EXCLUDED.customer_id,
			restaurant_id = EXCLUDED.restaurant_id,
			items = EXCLUDED.items,
			is_created = TRUE,
			last_core_event_ts = EXCLUDED.last_core_event_ts,
			updated_at = now()
		WHERE orders.last_core_event_ts < EXCLUDED.last_core_event_ts
	`, orderID, p.CustomerID, p.RestaurantID, itemsJSON, ts)
	return err
}

// ApplyItemsUpdate upserts just the items field, same last-write-wins rule.
// If the order doesn't exist yet, creates a placeholder row (is_created=FALSE)
// so the create event, whenever it arrives, has something to merge into.
func (s *Store) ApplyItemsUpdate(orderID string, items []events.Item, ts time.Time) error {
	itemsJSON, err := json.Marshal(toModelItems(items))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`
		INSERT INTO orders (order_id, items, last_core_event_ts, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (order_id) DO UPDATE SET
			items = EXCLUDED.items,
			last_core_event_ts = EXCLUDED.last_core_event_ts,
			updated_at = now()
		WHERE orders.last_core_event_ts < EXCLUDED.last_core_event_ts
	`, orderID, itemsJSON, ts)
	return err
}

// ApplyStatusUpdate upserts the status field. Tracked with its own
// last-write-wins timestamp, independent of core fields, and validates
// the transition is legal before writing.
func (s *Store) ApplyStatusUpdate(orderID, status string, ts time.Time) (applied bool, err error) {
	if !models.ValidStatuses[status] {
		return false, nil // silently reject garbage status, don't crash the consumer
	}

	// Check current status first so we can validate the transition.
	// (A small race window exists here under heavy concurrent load for
	// the SAME order+status-changing-simultaneously; see DESIGN.md for
	// why this tradeoff is acceptable at this scale.)
	var currentStatus string
	var currentTS time.Time
	row := s.db.QueryRow(`SELECT status, last_status_event_ts FROM orders WHERE order_id = $1`, orderID)
	scanErr := row.Scan(&currentStatus, &currentTS)

	if scanErr == nil {
		if !ts.After(currentTS) {
			return false, nil // stale event, ignore
		}
		if !models.IsValidTransition(currentStatus, status) {
			return false, nil // illegal transition, ignore (logged by caller)
		}
	}

	res, err := s.db.Exec(`
		INSERT INTO orders (order_id, status, last_status_event_ts, updated_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (order_id) DO UPDATE SET
			status = EXCLUDED.status,
			last_status_event_ts = EXCLUDED.last_status_event_ts,
			updated_at = now()
		WHERE orders.last_status_event_ts < EXCLUDED.last_status_event_ts
	`, orderID, status, ts)
	if err != nil {
		return false, err
	}
	rows, _ := res.RowsAffected()
	return rows > 0, nil
}

// ListOrders returns orders, optionally filtered by status, sorted by
// most-recently-updated first, with basic pagination.
func (s *Store) ListOrders(status string, limit, offset int) ([]models.Order, int, error) {
	args := []interface{}{}
	where := "WHERE is_created = TRUE"
	if status != "" {
		where += " AND status = $1"
		args = append(args, status)
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM orders " + where
	if err := s.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	args = append(args, limit, offset)
	query := `SELECT order_id, customer_id, restaurant_id, items, status, updated_at
		FROM orders ` + where + `
		ORDER BY updated_at DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []models.Order{}
	for rows.Next() {
		var o models.Order
		var itemsJSON []byte
		if err := rows.Scan(&o.OrderID, &o.CustomerID, &o.RestaurantID, &itemsJSON, &o.Status, &o.LastUpdated); err != nil {
			return nil, 0, err
		}
		json.Unmarshal(itemsJSON, &o.Items)
		out = append(out, o)
	}
	return out, total, rows.Err()
}

func toModelItems(in []events.Item) []models.Item {
	out := make([]models.Item, len(in))
	for i, it := range in {
		out[i] = models.Item{ItemID: it.ItemID, Qty: it.Qty}
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
