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

`backend/migrations/` contains the canonical baseline plus the current
forward-only feature migration:

```
000001_canonical_schema.up.sql  — final schema from zero plus required
                                  migration-owned seed rows (payment methods,
                                  platform configs, subscription config,
                                  variety catalog, support templates, freeze
                                  authority row). No .down.sql by design: the
                                  runner is forward-only and down files are
                                  never executed.
000003_terms_acceptance.up.sql  — canonical Terms acceptance ledger. Current
                                  chain head.
```

The 2026-12-16 consolidation replaced the former 000001–000225 chain with the
baseline (generated from a full replay of that chain on PostgreSQL 16; verified
equivalent). Git history preserves the old files for forensic lookup only.

Version `000002` (the old legacy KYC-column drop migration) was retired during
the canonical baseline cleanup: its columns (`users.is_id_verified`,
`users.is_farm_verified`, `users.id_verified_at`, `users.farm_verified_at`)
never exist in the baseline, so no migration may create-then-drop them. The
version gap is intentional; `000003` remains the head because it is already
the next forward-only migration and versions are never renumbered or reused.
`pkg/migration` sorts and applies the files by parsed version.

Do not restore old migration files under `backend/migrations/`. The canonical
baseline is the single source of truth for schema bootstrapping on a fresh
database; the chain is ordered `000001` → `000003`, with head `000003`.

## Adding new migrations

New schema changes are small forward-only migrations continuing after the
current head (`000003_terms_acceptance`; the next version is `000004`). Use
`NNNNNN_description.up.sql` naming.
No `.down.sql` files: the runner never executes them, and the boot/readiness
contract only tracks the forward chain head.

Seed and initialization ownership is unchanged by the consolidation:

- `cmd/migrate` applies the baseline, then seeds the geography master
  (`geography.Seed`), ensures the payment method catalog, and ensures the
  seller subscription config.
- `cmd/core_server` re-ensures the catalog on boot and bootstraps the finance
  system accounts. `platform_configs` rows remain migration-owned; no runtime
  healing is added.
