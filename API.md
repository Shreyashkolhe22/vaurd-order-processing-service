# API Specification

Base URL: `http://localhost:8080`

All responses are JSON.

---

## `GET /health`

Simple liveness check.

**Response `200 OK`**
```json
{ "status": "ok" }
```

---

## `GET /orders`

Returns the current (latest) state of orders.

### Query parameters

| Param    | Type   | Default | Notes                                              |
|----------|--------|---------|-----------------------------------------------------|
| `status` | string | (none)  | Filter to one status: `Received`, `Preparing`, `Complete`, `Cancelled` |
| `limit`  | int    | 50      | Max rows to return (capped at 200)                 |
| `offset` | int    | 0       | For pagination                                     |

Results are sorted by `lastUpdated` descending (most recently changed
orders first).

### Response `200 OK`

```json
{
  "orders": [
    {
      "orderId": "order-6a719bfa",
      "customerId": "cust-6",
      "restaurantId": "rest-2",
      "items": [
        { "itemId": "item-30", "qty": 1 },
        { "itemId": "item-18", "qty": 4 }
      ],
      "status": "Preparing",
      "lastUpdated": "2026-07-16T18:43:43.239428Z"
    }
  ],
  "pagination": {
    "total": 14,
    "limit": 50,
    "offset": 0
  }
}
```

### Examples

Get everything:
```bash
curl http://localhost:8080/orders
```

Only orders currently being prepared:
```bash
curl "http://localhost:8080/orders?status=Preparing"
```

Page 2, 10 per page:
```bash
curl "http://localhost:8080/orders?limit=10&offset=10"
```

### Notes

- Orders that only exist as "placeholder" rows (an update event arrived
  before its matching `order.create`) are **not** included in results
  until the actual `order.create` event has been processed. See
  `DESIGN.md` → "Out-of-order events" for why.
- `lastUpdated` reflects the most recent event applied to *either* the
  order's core fields or its status — whichever happened more recently.

---

## Event format (internal — NATS, not HTTP)

The backend doesn't expose an HTTP endpoint for submitting events —
events only arrive via NATS (subject `orders.events`), published by the
generator. Documented here for completeness since it's the other half
of the system's "API surface."

### Envelope (all events)

```json
{
  "eventId": "uuid",
  "type": "order.create | order.update.status | order.update.items",
  "timestamp": "RFC3339 timestamp",
  "payload": { ... }
}
```

### `order.create` payload
```json
{
  "orderId": "order-6a719bfa",
  "customerId": "cust-6",
  "restaurantId": "rest-2",
  "items": [{ "itemId": "item-30", "qty": 1 }]
}
```
Note: the spec says "your service generates the orderId," but since the
generator and backend are separate processes communicating asynchronously
over a fire-and-forget message bus, there's no request/response channel
for the backend to hand an ID back before the generator needs to send
follow-up update events for that order. So the generator pre-generates
the ID (client-side) and the backend treats it as the authoritative ID.
This is a common, accepted pattern for event-driven systems (client-side
ID generation, e.g. UUIDs) — discussed further in `DESIGN.md`.

### `order.update.status` payload
```json
{ "orderId": "order-6a719bfa", "status": "Preparing" }
```

### `order.update.items` payload
```json
{
  "orderId": "order-6a719bfa",
  "items": [{ "itemId": "item-14", "qty": 2 }]
}
```
