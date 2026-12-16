# Migrations

The server does not auto-run migrations. Run explicitly:

```bash
cd backend
go run ./cmd/migrate
```

## Executor authority

`pkg/migration` is the single executor for this chain: it resolves the chain
directory (`ResolveDir`), splits statements (`Split`), loads versions
(`LoadMigrations`), applies pending migrations in order (`Run`), and reports the
applied version (`CurrentVersion`). `cmd/migrate` is a thin CLI over it, and
`cmd/core_server` refuses to boot when the database is behind the chain head.

No other package may split, load, or apply migration SQL. A second executor
would give the database a second, incompatible `schema_migrations` ledger — the
defect this structure exists to prevent.

## Current state

`backend/migrations/` contains exactly one canonical baseline:

```
000001_canonical_schema.up.sql  — full schema from zero plus required
                                  migration-owned seed rows (payment methods,
                                  platform configs, subscription config,
                                  variety catalog, support templates, freeze
                                  authority row). No .down.sql by design: the
                                  runner is forward-only and down files are
                                  never executed.
```

There is no historical migration chain. The 2026-12-16 consolidation replaced
the former 000001–000225 chain with this baseline (generated from a full replay
of that chain on PostgreSQL 16; verified equivalent). Git history preserves the
old files for forensic lookup only.

Do not restore old migration files under `backend/migrations/`. The canonical
baseline is the single source of truth for schema bootstrapping on a fresh
database.

## Adding new migrations

New schema changes are small forward-only migrations continuing the sequence
(`000003_terms_acceptance` is the current head; the next version is `000004`).
Use `NNNNNN_description.up.sql` naming.
No `.down.sql` files: the runner never executes them, and the boot/readiness
contract only tracks the forward chain head.

Seed and initialization ownership is unchanged by the consolidation:

- `cmd/migrate` applies the baseline, then seeds the geography master
  (`geography.Seed`), ensures the payment method catalog, and ensures the
  seller subscription config.
- `cmd/core_server` re-ensures the catalog on boot and bootstraps the finance
  system accounts. `platform_configs` rows remain migration-owned; no runtime
  healing is added.
