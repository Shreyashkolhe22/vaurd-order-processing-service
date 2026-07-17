"""
Order Event Generator

Continuously publishes randomized order.create / order.update.status /
order.update.items events to NATS, simulating a live food-delivery app.

Update events only ever reference orders this generator has actually
created (tracked in-memory), so the stream is realistic. Occasionally
(see OUT_OF_ORDER_CHANCE) an update is deliberately published BEFORE its
create, and a duplicate event is deliberately replayed — on purpose, to
exercise the backend's out-of-order and idempotency handling.
"""

import asyncio
import json
import os
import random
import uuid
from datetime import datetime, timezone

import nats

NATS_URL = os.getenv("NATS_URL", "nats://localhost:4222")
SUBJECT = "orders.events"
EVENT_INTERVAL_SECONDS = float(os.getenv("EVENT_INTERVAL_SECONDS", "1.0"))
OUT_OF_ORDER_CHANCE = 0.08   # 8% of update events skip ahead of their create
DUPLICATE_CHANCE = 0.05      # 5% of events get replayed once, verbatim

CUSTOMERS = [f"cust-{i}" for i in range(1, 21)]
RESTAURANTS = [f"rest-{i}" for i in range(1, 11)]
MENU_ITEMS = [f"item-{i}" for i in range(1, 31)]

STATUS_FLOW = {
    "Received": ["Preparing", "Cancelled"],
    "Preparing": ["Complete", "Cancelled"],
}

created_orders = {}  # order_id -> current status
pending_replay = []  # events queued to be re-published as duplicates


def now_iso():
    return datetime.now(timezone.utc).isoformat()


def random_items():
    n = random.randint(1, 4)
    return [{"itemId": random.choice(MENU_ITEMS), "qty": random.randint(1, 5)} for _ in range(n)]


def envelope(event_type, payload):
    return {
        "eventId": str(uuid.uuid4()),
        "type": event_type,
        "timestamp": now_iso(),
        "payload": payload,
    }


def make_create_event():
    order_id = f"order-{uuid.uuid4().hex[:8]}"
    payload = {
        "orderId": order_id,
        "customerId": random.choice(CUSTOMERS),
        "restaurantId": random.choice(RESTAURANTS),
        "items": random_items(),
    }
    created_orders[order_id] = "Received"
    return envelope("order.create", payload)


def make_status_event():
    eligible = [oid for oid, st in created_orders.items() if st in STATUS_FLOW]
    if not eligible:
        return None
    order_id = random.choice(eligible)
    next_status = random.choice(STATUS_FLOW[created_orders[order_id]])
    created_orders[order_id] = next_status
    return envelope("order.update.status", {"orderId": order_id, "status": next_status})


def make_items_event():
    if not created_orders:
        return None
    order_id = random.choice(list(created_orders.keys()))
    return envelope("order.update.items", {"orderId": order_id, "items": random_items()})


async def publish(nc, event):
    await nc.publish(SUBJECT, json.dumps(event).encode())
    if random.random() < DUPLICATE_CHANCE:
        pending_replay.append(event)


async def main():
    print(f"connecting to NATS at {NATS_URL} ...")
    nc = await nats.connect(NATS_URL)
    print(f"connected. publishing to '{SUBJECT}' every ~{EVENT_INTERVAL_SECONDS}s")

    try:
        while True:
            roll = random.random()

            if roll < 0.35 or not created_orders:
                event = make_create_event()
            elif roll < 0.75:
                event = make_status_event()
            else:
                event = make_items_event()

            if event:
                # Occasionally fire an update BEFORE a matching create
                # deliberately, to prove the backend handles out-of-order.
                if event["type"] != "order.create" and random.random() < OUT_OF_ORDER_CHANCE:
                    print(f"  [chaos] delaying an update event to arrive out of order")
                    asyncio.get_event_loop().call_later(
                        3, lambda e=event: asyncio.create_task(publish(nc, e))
                    )
                else:
                    await publish(nc, event)
                    print(f"published {event['type']} eventId={event['eventId'][:8]}")

            # Replay a queued duplicate occasionally
            if pending_replay and random.random() < 0.3:
                dup = pending_replay.pop(0)
                await nc.publish(SUBJECT, json.dumps(dup).encode())
                print(f"  [chaos] replayed duplicate eventId={dup['eventId'][:8]}")

            await asyncio.sleep(EVENT_INTERVAL_SECONDS)
    except asyncio.CancelledError:
        pass
    finally:
        await nc.drain()


if __name__ == "__main__":
    try:
        asyncio.run(main())
    except KeyboardInterrupt:
        print("\nstopped.")
