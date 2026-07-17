# Food Delivery Order Processing Service

A small event-driven backend that ingests a continuous stream of order
events (creates + updates), keeps each order's latest state in Postgres,
and exposes a REST API that always returns the current state of every
order.

## Architecture

```
Generator (Python)  --publishes-->  NATS  --consumes-->  Backend (Go)  <--reads/writes-->  PostgreSQL
                                                              |
                                                        HTTP REST API
                                                       (GET /orders)
```

- **Generator** (Python): continuously emits randomized `order.create`,
  `order.update.status`, and `order.update.items` events onto NATS. It
  also deliberately injects out-of-order and duplicate events sometimes,
  to prove the backend handles them correctly (see `DESIGN.md`).
- **NATS**: lightweight message broker connecting the two services.
- **Backend** (Go + Fiber): subscribes to NATS, applies each event to
  Postgres with idempotent, last-write-wins upserts, and serves
  `GET /orders`.
- **PostgreSQL**: stores the latest snapshot of every order.

See `DESIGN.md` for the full reasoning behind these choices, and
`API.md` for the API spec.

## Prerequisites

- Docker Desktop (with Docker Compose)

That's it — everything else (Go, Postgres, NATS, Python) runs inside
containers.

## Running everything

From the project root:

```bash
docker compose up --build
```

This starts, in order: Postgres (with the schema auto-applied),
NATS, the Go backend, and the Python generator. The generator starts
publishing fake events immediately, and the backend starts consuming
them right away.

Watch it work:

```bash
curl http://localhost:8080/orders
```

Re-run that a few times — you'll see new orders appear and existing
orders' status/items change as the generator keeps producing events.

To stop everything:

```bash
docker compose down
```

To stop and wipe the database too:

```bash
docker compose down -v
```

## Running components individually (for development)

**Backend only** (needs Postgres + NATS running, e.g. via
`docker compose up postgres nats`):

```bash
cd backend
go run ./cmd/server
```

Environment variables (all optional, shown with defaults):
```
DATABASE_URL=postgres://postgres:postgres@localhost:5432/orders?sslmode=disable
NATS_URL=nats://localhost:4222
PORT=8080
```

**Generator only:**

```bash
cd generator
pip install -r requirements.txt
python generate_events.py
```

Environment variables:
```
NATS_URL=nats://localhost:4222
EVENT_INTERVAL_SECONDS=1.0
```

## Project layout

```
.
├── backend/            # Go backend service
│   ├── cmd/server/      # entrypoint
│   └── internal/
│       ├── api/         # HTTP handlers
│       ├── consumer/    # NATS event consumer
│       ├── db/          # Postgres access + upsert logic
│       ├── events/      # event envelope/payload types
│       └── models/      # Order model + status transition rules
├── generator/           # Python fake-event generator
├── migrations/          # SQL schema
├── docker-compose.yml
├── README.md
├── API.md
└── DESIGN.md
```
