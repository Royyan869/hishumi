# Migrations

The server does not auto-run migrations. Run explicitly:

```bash
cd backend
go run ./cmd/migrate
```

## Executor authority

`pkg/migration` is the single executor for this chain: it resolves the chain
directory (`ResolveDir`), splits statements (`Split`), loads versions
(`LoadMigrations`), applies pending migrations in order (`Run`), reads the
applied ledger (`LoadApplied`), and validates exact chain/ledger identity
(`ValidateApplied`). `cmd/migrate` is a thin CLI over it, and `cmd/core_server`
refuses to boot unless the applied ledger matches the canonical chain exactly.

No other package may split, load, or apply migration SQL. A second executor
would give the database a second, incompatible `schema_migrations` ledger — the
defect this structure exists to prevent.

## Current state

`backend/migrations/` contains one clean canonical baseline that builds the
current Hishumi schema on an empty PostgreSQL database:

```
000001_canonical_schema.up.sql  — complete current schema from zero plus
                                  required migration-owned seed rows (payment
                                  methods, platform configs, subscription config,
                                  variety catalog, support templates, freeze
                                  authority row, and Terms acceptance schema).
                                  Includes the canonical outbox envelope,
                                  consumer inbox, and AuditPort storage directly.
```

The chain is ordered `000001` only, with head `000001` (version `1`). The next
new migration uses version `000002` (`000002_<description>.up.sql`).

The baseline intentionally contains no legacy audit tables, no legacy outbox
repair, no backfill/repair migrations, no create-then-drop steps, and no
compatibility path for the retired historical ledger. Rebuild local
development/test databases from this baseline instead of preserving historical
migration state. Do not restore old migration files under `backend/migrations/`;
the canonical baseline is the single source of truth for schema bootstrapping.

## Ledger validation

`schema_migrations` stores `(version, name, applied_at)`. Execution and boot
guards compare the applied ledger with the canonical chain, not only
`MAX(version)`:

- an empty ledger is a valid prefix for a fresh database;
- an already-migrated database must match every chain migration in order and
  name;
- unknown, renamed, out-of-order, higher-version, or legacy ledger entries are
  rejected as incompatible schema, never treated as ready.

## Adding new migrations

New schema changes are forward-only migrations continuing after the current
head (`000001_canonical_schema`; the next version is `000002`). Use
`NNNNNN_description.up.sql` naming. No `.down.sql` files: the runner never
executes them.

Seed and initialization ownership:

- `cmd/migrate` applies the baseline, then seeds the geography master
  (`geography.Seed`), ensures the payment method catalog, and ensures the
  seller subscription config.
- `cmd/core_server` re-ensures the catalog on boot and bootstraps the finance
  system accounts. `platform_configs` rows remain migration-owned; no runtime
  healing is added.
