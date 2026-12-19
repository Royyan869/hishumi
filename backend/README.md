# HiShumi Backend

Go API server for the HiShumi marketplace platform. Gin framework, Firebase auth, Midtrans payments, PostgreSQL, Redis.

- Production entrypoint: [`cmd/core_server/main.go`](cmd/core_server/main.go)
- Route registration: [`cmd/core_server/routes_core.go`](cmd/core_server/routes_core.go)
- Migration governance: [`migrations/README.md`](migrations/README.md)
- Entrypoint classification: [`cmd/README.md`](cmd/README.md)

---

## Prerequisites

| Tool | Version | Notes |
|---|---|---|
| Go | 1.25+ | `go version` |
| PostgreSQL | 14+ | local or Docker |
| Redis | 6+ | local or Docker |
| Docker (optional) | any | `docker-compose up -d` starts Postgres + Redis |
| Firebase service account | — | JSON key file, see env setup |

---

## Setup from Zero

### 1. Start infrastructure

```bash
# From repo root
docker-compose up -d
# Starts PostgreSQL on :5432 and Redis on :6379
```

### 2. Configure environment

```bash
cd backend
cp .env.example .env
# Edit .env — set DB credentials, Firebase project, Midtrans keys
# Minimum required: DB_*, FIREBASE_PROJECT_ID, FIREBASE_SERVICE_ACCOUNT_KEY_PATH
```

Key env vars (see [`.env.example`](.env.example) for full list):

| Variable | Default | Required |
|---|---|---|
| `DB_HOST` | `localhost` | Yes (or set `DATABASE_URL`) |
| `DB_PORT` | `5432` | Yes (or set `DATABASE_URL`) |
| `DB_USER` | `hishumi` | Yes (or set `DATABASE_URL`) |
| `DB_PASSWORD` | — | Yes (or set `DATABASE_URL`) |
| `DB_NAME` | — | Yes (or set `DATABASE_URL`) |
| `DB_SSLMODE` | `disable` | `require` in production |
| `DATABASE_URL` | — | Overrides all `DB_*` when set (Railway / managed Postgres) |
| `REDIS_HOST` | `localhost` | Yes (or set `REDIS_URL`) |
| `REDIS_URL` | — | Overrides all `REDIS_*` when set; `rediss://` enables TLS |
| `REDIS_TLS` | `false` | `true` for managed Redis that terminates TLS |
| `FIREBASE_PROJECT_ID` | — | Yes |
| `FIREBASE_SERVICE_ACCOUNT_JSON` | — | Container path: full service-account JSON (entrypoint materializes the file) |
| `FIREBASE_SERVICE_ACCOUNT_KEY_PATH` | `./configs/firebase-service-account.json` | Non-container path: file on disk |
| `JWT_SECRET` | — | Yes in staging/production (min 32 chars, no placeholders) |
| `MIDTRANS_SERVER_KEY` | — | For payment flows |
| `MIDTRANS_CLIENT_KEY` | — | For payment flows |
| `MIDTRANS_ENVIRONMENT` | `sandbox` | `sandbox` in this build (production is forbidden) |
| `MIDTRANS_NOTIFICATION_URL` | — | Yes for payment flows (absolute https URL, canonical callback path) |
| `DEV_MOCK_FIREBASE_AUTH` | `false` | Set `true` for local dev without Firebase |

### 3. Run migrations

```bash
cd backend
go run ./cmd/migrate
# Applies all pending top-level migrations in backend/migrations/NNNNNN_*.up.sql
# Tracks applied versions in schema_migrations table
```

Run this before starting `core_server`. The server does not auto-apply migrations, and it refuses to boot unless the applied migration ledger matches the canonical chain exactly.

The command delegates to `pkg/migration`, the single migration executor: one package resolves, splits, loads, and applies the chain, so the CLI, the server's boot check, and the test bootstrap can never disagree about what the schema should be.

> **Do not use the external `migrate` CLI.** It writes a different `schema_migrations` table schema. Mixing it with `go run ./cmd/migrate` on the same database corrupts the migration state. Always use `go run ./cmd/migrate`.

See [`migrations/README.md`](migrations/README.md) for migration authoring rules.

#### PostgreSQL volume reset / empty database

Railway's healthcheck runs during deployment, not as continuous monitoring. If
the PostgreSQL volume is reset or recreated, the database is empty and a backend
process that is already running does **not** re-run migrations. In that state
`/health/ready` now returns **503** because the canonical migration ledger is
missing or does not match the migration chain.

Recovery is a normal backend **redeploy** (not a rollback/restore), but only if
migrations are enabled at container start: `docker-entrypoint.sh` runs
`hishumi-migrate` when `RUN_MIGRATIONS_AT_STARTUP=true` (the default). If that
flag is disabled, a redeploy alone does not guarantee the schema is restored;
verify the flag is active before recovery. Then verify:

- deployment log: `schema version ... -> <chain_head>` and `schema_version_current`;
- `GET /health/ready` returns 200 with `schema.ready=true` and
  `schema.reason="current"` (the applied ledger matches `schema.chain_head`);
- backend/PostgreSQL logs contain no `SQLSTATE 42P01` (e.g. `relation "users" does not exist`).

Do not start a second migration executor or apply migrations from a request
handler. `pkg/migration` remains the only authority.

### 4. Reference data (canonical)

Legacy seed CLIs (`cmd/seed`, `cmd/seed-demo`, `cmd/dev-reset-data`) were purged
and must not be recreated. Future seed needs are designed from the validated
codebase, never by reviving the removed runners.

Reference data that the runtime requires is **not** created by any seeder. It comes from two
authorities, both applied automatically:

- `go run ./cmd/migrate` applies the schema + migrations and then calls
  `geography.Seed` (geography master) and the canonical **payment method catalog**
  ensure. The catalog restores only *missing* `payment_methods` rows and never
  rewrites an admin-managed fee/enabled/ordering.
- `go run ./cmd/core_server` re-ensures the payment method catalog on every boot
  and bootstraps the finance system accounts. Neither is optional, because a
  migration ledger never replays an applied version — a reference row removed
  after its migration ran cannot come back any other way.

Verify: `curl -s localhost:8080/health/ready | jq .payment_catalog` reports
`{"state":"ready","missing":[],"enabled_count":N}`. `enabled_count: 0` is a valid
state — the catalog exists but no method has been enabled/priced yet, so every
payment surface correctly reports "no payment method available" until an admin
enables at least one under **Platform → Payment Methods**.

### 5. Create admin user

The admin panel cannot create an admin itself. Bootstrap the first admin with
the canonical out-of-band CLI `go run ./cmd/bootstrap-admin --user-id <uuid>` (or
`--email <email>`), which promotes one existing verified active user to the canonical admin
role and grants that same entire universe.

#### Provision the Firebase identity for the dev admin (Admin dashboard login)

The `bootstrap-admin` CLI creates the HiShumi **DB** admin identity only. To sign in to the Admin dashboard you
also need a real **Firebase Auth** account whose email matches that HiShumi admin
(`admin@test.local`), because `/api/v1/auth/firebase/exchange` resolves an unknown Firebase UID by
email and links it to the existing DB row. Without it, the normal Firebase login cannot succeed.

```bash
cd backend
read -s PW   # silent: not echoed, not in shell history
printf '%s' "$PW" | go run ./cmd/dev-firebase-admin --email admin@test.local --password-stdin
```

- **Development only.** The command refuses to run unless `ENV=development` (an unset `ENV`
  defaults to `production`, so it fails closed).
- **Provisioning only.** It creates (or reports) the Firebase Auth user. It never creates a
  HiShumi DB user, never grants capabilities or roles, never issues session tokens, and never
  bypasses Firebase login or the exchange. Login still goes through the normal Firebase flow.
- **Idempotent.** If the Firebase user already exists it is left untouched (`already_exists`,
  password preserved). A disabled user is reported (`exists_disabled`), never silently enabled.
- **Password handling.** The password is read from stdin only (`--password-stdin`); it is never
  accepted as an argument, logged, printed, or stored. Prerequisite: a valid
  `FIREBASE_SERVICE_ACCOUNT_KEY_PATH` and `FIREBASE_PROJECT_ID` (see the env table above).

### 6. Run the server

```bash
# Windows or any shell
cd backend && go run ./cmd/core_server

# Linux/Mac if make is installed
cd backend && make run
```

Server listens on `PORT` (default `8080`). Health: `GET /health` (not under `/api/v1/`).
Additional probes: `GET /health/ready`, `GET /health/live`.

---

## Common Commands

```bash
# Build
go build ./...

# Test all packages
go test ./...

# Test finance suite only (CI-safe, no DB)
go test ./internal/finance/... ./internal/finance/verifier ./internal/finance/worker -count=1 -timeout 60s

# Test commerce/order suite
go test ./internal/commerce/order/... -count=1 -timeout 90s

# Lint
golangci-lint run

# Format
go fmt ./...
```

---

## Directory Layout

```
backend/
├── cmd/               Entrypoints and dev tools — see cmd/README.md
│   ├── core_server/   Production HTTP server (only this runs in prod)
│   ├── migrate/       Migration runner
│   └── corpus_driver/ CI scenario runner
├── internal/          Domain code (DDD/Clean Architecture)
│   ├── commerce/      Orders, For Sale, auctions, checkout, negotiation
│   ├── finance/       Ledger, withdrawals, refunds, billing
│   ├── governance/    Resolution cases, moderation, warnings
│   ├── interaction/   Chat, notifications, ratings
│   ├── social/        Content, follows, likes, comments
│   └── user/          Auth, profiles, seller, verification
├── migrations/        Canonical PostgreSQL baseline (000001) + forward-only migrations
├── docs/              Generated Swagger/API docs (docs.go, swagger.*)
├── pkg/               Shared infrastructure (db, redis, firebase, config)
└── scripts/           Guard scripts and CI helpers
```

---

## Realtime and Outbox Architecture

**Status: PHASE 2A - CLOSED; PHASE 2B.1 `order.paid`, PHASE 2B.2 `order.shipped`, PHASE 2B.3 `order.completed`, and PHASE 2B.4 auction participant state realtime implemented; PHASE 2C mobile app-root realtime coordinator implemented**
**Deployment constraint: one backend instance**
**Delivery semantics: at-least-once outbox effect execution**

### Canonical authorities

| Concern | Canonical authority |
|---|---|
| Outbox claim / retry / dead-letter lifecycle | `internal/worker.OutboxWorker` — the only outbox consumer |
| Realtime outbox effect | `internal/worker.RealtimeEffect` |
| WebSocket event formatting and routing | `internal/realtime.Dispatcher` |
| In-process WebSocket delivery | `internal/realtime.Hub` |
| Event identity | the outbox row ID, used as the WebSocket envelope `id` |
| Business state | remains with its owning domain; realtime only signals a change |

A domain transaction writes the outbox row. The worker claims the row once,
then executes the registered effects for that event type. Realtime delivery is
one effect of that lifecycle; there is no second realtime worker and no separate
claim/retry path.

Delivered realtime effects: `chat.room.created`, `chat.room.updated`,
`notification.created`, `notification.updated`, `order.updated`,
`post.engagement.changed`, `user.graph.changed`, `auction.bid.updated`,
`auction.ended`, and `auction.waiting_settlement`.

Social realtime has ONE contract per concept:

- `post.engagement.changed` covers `post.liked`, `post.unliked`,
  `comment.created`, and `comment.reply`, targeted to the post owner, the actor,
  and the reply target (never feed viewers). `post.unliked` is a realtime-only
  business event: the notification pipeline has no unlike notification, so this
  event exists solely so the post owner's engagement count converges.
- `user.graph.changed` covers `user.followed`, `user.unfollowed`, and
  `user.blocked`, delivered to BOTH users in the relationship. The frame carries
  no counts; each side re-reads its canonical follow stats/lists over REST.

`order.updated` is the SINGLE outbound order contract. Every order lifecycle
business event (`order.created`, `order.paid`, `order.shipped`,
`order.completed`, `order.cancelled`, `order.cancelled_timeout`,
`order.expired`, `order.refunded`, `order.partially_refunded`,
`order.confirmation_extended`) is composed as
**realtime → notification** so a realtime delivery failure cannot cause the
idempotent notification effect to re-run; a notification failure may re-send the
idempotent order invalidation frame. The frame carries only `order_id` and a
status hint; payment, shipping, tracking, escrow, and financial fields are never
forwarded. `order.completed` is distinct from `money.released`: completion is
order lifecycle, while `money.released` remains the audit-only financial event
emitted in the same transaction.

Chat read is server-authoritative: `POST /chat/rooms/:room_id/read` accepts no
client timestamp. It accepts an optional `last_message_id` boundary (the latest
message the client rendered); the server derives the read cursor from that
message's stored `(created_at, id)` identity. Without a boundary, explicit
mark-all uses the server read instant (timestamp-only form). The response is
`{room_id, unread_count, last_read_at, last_read_message_id}`; a read-state
`chat.room.updated` frame also carries `read_at` + `last_read_message_id` for
other sessions.

The read cursor is ONE tuple `(last_read_at, last_read_message_id)` — the same
total order the message thread uses (`created_at, id`). The id is a deterministic
tie-break for two messages sharing one microsecond, never a clock. All writers
(`MarkAsRead`, `SendMessage`, system messages) advance it through one atomic
`INSERT ... ON CONFLICT DO UPDATE ... WHERE (stored) < (candidate)` statement, so
a concurrent older boundary can never move the cursor backwards. Unread counts
and notification sync are evaluated against the SAME tuple.

Timestamps crossing message events, read events and REST responses are
normalized to PostgreSQL `timestamp with time zone` precision (microseconds) at
the source. Read notification sync only completes notifications whose referenced
message is at or before the read boundary; a newer — including concurrently
inserted — notification stays unread.

Auction frames are participant invalidations only: `auction_id` and the event
type, never bidder identity, current bid, winner identity, end time, shipping,
or settlement data. The producer captures the previous leader under the auction
row lock and writes the outbid transition into the existing
`auction.bid.placed` payload. The notification consumer emits
`auction.bid.outbid` only for that exact leading → outbid transition, keyed by
the causing bid ID so retries deduplicate while two legitimate outbids remain
distinct. Every accepted bid emits one `auction.bid.updated` carrying the
server-resolved distinct-bidder audience; the dispatcher delivers it to the
seller plus that audience. Anti-snipe `auction.extended` remains an audit/business
event only because the same bid's `auction.bid.updated` REST reread already
contains the new end time; it must not add a second realtime invalidation.
Auction end/settlement events carry the same server-resolved audience. Audience
IDs are never copied into the WebSocket frame.

### Delivery and retry semantics

- Fanout handlers execute **sequentially** in the order they were registered.
- Execution stops at the first handler error.
- A failed event is retried as a whole; the next attempt starts again from the
  **first** handler.
- An effect that succeeded before the failure is therefore executed again on
  retry.
- Retries use exponential backoff and eventually move to `dead_letter` after
  the configured maximum attempts. Once dead-lettered, no further effect runs
  without an explicit replay.
- There is **no exactly-once guarantee**. Duplicate delivery and duplicate
  effect execution must be expected.
- Handler order is guaranteed only **within one event**. Event order across
  rows is not a business guarantee: retries, backoff, and multiple claimants
  can change processing order.

### Idempotency requirement

Every fanout effect MUST be idempotent. A non-idempotent effect can be executed
multiple times whenever a later handler fails and the event is retried.

The realtime effect is idempotent by design: it sends an invalidation signal
with the stable outbox event ID, and clients converge from canonical REST state.
Duplicate frames are acceptable; the frame is never business truth.

Before adding realtime as a second effect on a business event, place the
realtime effect first in the fanout (so a realtime failure does not cause a
successful business effect to re-run), and keep the business effect idempotent
for failures of other effects.

### Single-instance deployment constraint

`internal/realtime.Hub` is an in-process registry. Session eviction
(`EvictUser` / `EvictFamily` / `EvictSession`) closes sockets only in the
process that owns the Hub. Realtime event delivery is also local to the process
that claims the outbox row.

The current deployment contract is therefore **exactly one backend instance**.
Running more than one backend replica without additional fan-out would allow:

- a socket on another instance to survive session revocation;
- a realtime event claimed on one instance to be delivered only to connections
  on that instance;
- `user.banned` / moderation eviction to affect only the claiming instance.

### Multi-instance prerequisites

Horizontal scaling is unsupported until both of the following exist:

1. Redis Pub/Sub (or an equivalent existing-infrastructure mechanism) fans out
   realtime envelopes to every instance's local Hub.
2. Session revocation/eviction is propagated to every instance, either through
   the same fan-out or through an equivalent authoritative coordination path.

Until then, deployment must remain single-instance. Presence already uses Redis
Pub/Sub for presence events only; that is not a substitute for business-event
fan-out or session-eviction propagation.

### Accepted limitations

- Self-delete's already-deleted no-op path skips local eviction. The first
  successful deletion already revokes sessions and evicts local sockets; the
  mobile client also disconnects its WebSocket on sign-out; and the 54-second
  `WritePump` lifecycle check closes non-active accounts as a fallback. This is
  accepted under the current single-instance lifecycle.
- A connection that cannot be reached by the local Hub must be closed by the
  existing lifecycle/expiry fallbacks until cross-instance eviction exists.

### Explicitly deferred

- Realtime effects for the remaining order transitions (payment is represented
  by `order.paid`, shipping by `order.shipped`, receipt/completion by
  `order.completed`), rating, and For Sale events. Auction participant state is
  now delivered as Phase 2B.4.
- ~~Mobile consumption of `order.paid` invalidation~~ — delivered in Phase 2C
  through the single app-root mobile `RealtimeCoordinator`.
- ~~Removal of mobile order polling and periodic notification reconciliation~~ —
  Phase 2C removes order polling and the 10-second notification cadence; REST
  re-reads are triggered by realtime events, reconnect/resume recovery,
  explicit refresh, and mutations.
- Auction room decision and any room-subscription redesign.
- Cross-instance Redis fan-out for business events and session eviction.
- Exactly-once delivery, event replay, and per-effect delivery checkpoints.

---

## Artifact / Log Policy

- **Never commit** `backend/scenario_logs/`, `backend/audit_runs/`, or `backend/logs/` — all gitignored.
- **Never commit** `.log`, `.exe`, `.ps1`, or `.patch` files in `backend/`.
- Compiled binaries go to `backend/bin/` (gitignored).

---

## Troubleshooting

| Problem | Fix |
|---|---|
| `ping failed: dial tcp: connection refused` | Start PostgreSQL: `docker-compose up -d` |
| `Failed to read migrations directory` | Run from `backend/` dir, not repo root |
| `pq: relation "schema_migrations" does not exist` | Run `cd backend && go run ./cmd/migrate` before starting the server |
| `Firebase: could not fetch token` | Check `FIREBASE_SERVICE_ACCOUNT_KEY_PATH` and file existence |
| Port 8080 in use | Change `PORT=` in `.env` |
| Legacy golang-migrate table or dirty state | The external `migrate` CLI is unsupported — its `schema_migrations` shape is incompatible with the canonical runner. Recreate the DB (or drop the legacy table) and rerun `go run ./cmd/migrate`. |
