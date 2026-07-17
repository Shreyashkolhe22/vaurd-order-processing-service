# Design Document

## Architecture overview

```
Generator (Python) --publish--> NATS --consume--> Backend (Go/Fiber) <--> PostgreSQL
                                                          |
                                                    GET /orders (REST)
```

Two independent processes connected by a message broker, so neither
needs to know the other exists. The backend is the only thing that
touches the database.

## Why NATS (not Kafka, not direct HTTP)

The JD lists Kafka and NATS as equally acceptable, so either satisfies
the "matches our stack" bar. I chose **NATS** over Kafka because:

- It's a single, simple process — no Zookeeper/KRaft cluster to reason
  about, which keeps the docker-compose setup and the mental model
  small, without sacrificing being a real, production-grade broker.
- For this problem's scale (a single stream of order events, one
  consumer group), Kafka's extra machinery (partitions, offsets,
  consumer group rebalancing) buys nothing I actually need here.
- A **queue group** subscription in NATS gives me the one Kafka feature
  I do care about — being able to run multiple backend instances later
  and have events load-balanced across them — without the operational
  overhead.

I did **not** go with a direct HTTP call from generator to backend,
because that would mean the generator has to know the backend's
location, wait on it synchronously, and effectively couples two
things that should be independent. A broker in the middle is closer to
how Vaurd's own event-driven architecture is described in the JD.

## Data model

One table, `orders`, holding only the **current** snapshot per order —
not a full event log — because the only thing the API needs to serve is
"what's true right now." Two extra columns make the tricky behavior
possible:

- `last_core_event_ts` / `last_status_event_ts` — the timestamp of the
  most recent event applied to that part of the row. Two separate
  timestamps (not one) because item-updates and status-updates are
  logically independent streams; an old item-update shouldn't be
  compared against a newer status-update timestamp or vice versa.
- `is_created` — distinguishes a "real" order from a placeholder row
  that only exists because an update arrived before its create.

A second table, `processed_events`, records every `eventId` we've
handled, purely to make duplicate detection a simple primary-key check.

## Answers to the design considerations

### Out-of-order events (update before create)

**Decision:** accept it. If `order.update.status` or
`order.update.items` arrives for an unknown `orderId`, the backend
creates a placeholder row (`is_created = FALSE`) holding whatever field
that event carries. When the real `order.create` arrives later, it's an
upsert (`ON CONFLICT DO UPDATE`) that fills in the rest and flips
`is_created = TRUE`.

Placeholder rows are excluded from `GET /orders` results until
`is_created = TRUE`, so a reviewer never sees a half-populated order.

I rejected the alternative (buffer/reject updates for unknown orders
and hope the create shows up later) because it adds a retry queue and
a "give up after N attempts" policy for not much benefit — the upsert
approach handles it in one atomic SQL statement.

### Concurrency (many events for the same order close together)

**Decision:** push the correctness guarantee into the database, not
application-level locks. Every write is a single atomic
`INSERT ... ON CONFLICT DO UPDATE ... WHERE <my_event_ts> > <stored_ts>`
statement. Postgres serializes concurrent writes to the same row itself
(row-level locking under the hood), so two goroutines racing to update
the same order can't corrupt it or interleave partial writes — the
database resolves the race, and the losing write simply doesn't apply
because its timestamp comparison fails.

I chose this over an in-app mutex-per-order map because it works
correctly even if I later run multiple backend instances (a mutex in
one process's memory wouldn't protect against a second instance).

*Known trade-off:* the status-transition validation
(`ApplyStatusUpdate`) does a `SELECT` then an `UPDATE` as two
statements, not one atomic statement, so there's a narrow race window
if two status updates for the *same order* arrive at almost the exact
same instant on different goroutines — both could read the same "before"
status and both consider their transition valid. At this system's scale
(one backend instance, generator producing ~1 event/sec) this is
vanishingly unlikely and low-stakes if it happens. At higher throughput
or multiple backend instances, the fix is wrapping that check in a
`SELECT ... FOR UPDATE` transaction, or moving the transition check into
the same single UPDATE statement with a `CASE` expression.

### Duplicate / replayed events (idempotency)

**Decision:** two layers, both idempotent:

1. **Exact duplicates** (same `eventId` seen twice — e.g. NATS
   redelivery): the `processed_events` table is checked first; if the
   `eventId` is already there, the event is dropped, full stop.
2. **Semantic duplicates** (different `eventId`, same effective change,
   or a genuinely stale event): the `last_*_event_ts` comparison in the
   upsert means applying the same state twice is a no-op — the second
   write's `WHERE` clause fails because the timestamp isn't strictly
   newer.

Together this means the consumer can safely be at-least-once (it's
fine if NATS or a retry redelivers a message) without ever
double-applying an effect. I proved this works: the generator
deliberately replays ~5% of events, and the backend log shows them
being skipped (`consumer: skipping duplicate event ...`) rather than
double-counted.

### Status transitions

**Decision:** enforced, not a free-for-all. Valid forward paths:
`Received → Preparing → Complete`, with `Cancelled` reachable from
`Received` or `Preparing`. `Complete` and `Cancelled` are terminal —
nothing can leave them. An event requesting an illegal transition
(e.g. `Complete → Preparing`) is logged and silently dropped rather
than crashing the consumer or corrupting state — a bad/malicious event
shouldn't be able to take down event processing for everyone else.

### Throughput / scaling

**Decision, and why it holds up:**
- NATS **queue groups** mean I can run N backend instances and NATS
  will spread the load across them with zero code changes — the
  subscription code already asks for this (`QueueSubscribe`).
- All writes are single, indexed, primary-key upserts — cheap and
  predictable regardless of table size.
- `GET /orders` is a simple indexed `SELECT` (indexes on `status` and
  `updated_at`) with pagination, so response time doesn't degrade as
  the order count grows.
- The one thing that would need revisiting at serious scale (thousands
  of events/sec) is the two-statement status-transition check
  mentioned above — everything else is already safe to horizontally
  scale.

### "Latest" guarantees for the List API

**Decision:** the API reads directly from the same Postgres table the
consumer writes to — there's no cache, no separate read model, no
eventual-consistency lag to reason about. The moment a write commits,
the next `GET /orders` reflects it. The trade-off is that every read
hits the database directly; if this needed to serve very high read
QPS later, I'd add a read replica or cache in front — but that's not a
problem this assignment's scale has.

## What I'd do differently at real production scale

- Wrap the status-transition check in a single atomic SQL statement
  (or a short transaction with row locking) to close the race window
  noted above.
- Move from NATS core pub/sub to NATS JetStream (or Kafka) for durable,
  replayable message storage — right now, if the backend is down when
  an event is published, that event is lost. At this assignment's
  scale that's an acceptable, explicitly-noted trade-off; in
  production I'd want durability.
- Add structured logging/metrics (event processing latency, drop
  counts) instead of plain `log.Printf`.
