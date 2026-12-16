# HiShumi Anti-Pattern Taxonomy — Assessment Reference

**Status:** ACTIVE / FOUNDATION reference.
**Authority:** Subordinate to `cara-kerja.md`, `GUIDE_CLEANUP.md`, `HISHUMI_CLEANUP_FIRST.md`; governed by `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`.
**Purpose:** Fixed vocabulary for future assessments (Phases 2–5). A category match focuses investigation; it never by itself proves a defect. Every future issue must cite required evidence from this file.
**Global evidentiary floor:** File length, class length, number of interfaces, or number of layers is NEVER sufficient evidence alone. Each category below states what else is required. Unlisted observations go to the registry with category `PENDING` and must not block a scope.

---

## 1. Spaghetti Code

- **Definition:** Control/data flow tangled across units so behavior cannot be traced to one authority and one lifecycle.
- **Observable indicators:** Untraceable call chains; flags threaded through unrelated layers; same outcome reachable via contradictory paths.
- **Evidence required:** Traced flow (entry → branches → exits) showing contradictory or untraceable authority; `path:line` refs for each hop; failing or divergent behavior proof.
- **Common false positives:** Long but linear pipelines; verbose but single-authority orchestration.

## 2. God Object / God Class

- **Definition:** One unit owns multiple independent business authorities or lifecycles that should have separate owners.
- **Observable indicators:** Single class/service owns unrelated concepts; changes for independent reasons collide in one file.
- **Evidence required:** List of distinct authorities owned + per-authority producer/consumer refs; proof that changes for reason A risk behavior of concept B (or forced co-deployment/co-migration).
- **Common false positives:** Large façade with delegated authorities; generated code; a legitimately central aggregate with one invariant.

## 3. Boat Anchor

- **Definition:** Retained artifact (code, dependency, infra, flag) serving no current requirement but carried "just in case."
- **Observable indicators:** Unused capability with maintenance cost; dependency kept for a removed feature.
- **Evidence required:** Zero-legitimate-consumer proof (reference search + runtime/config evidence) + absence of explicit current requirement from Owner.
- **Common false positives:** Seasonal/flag-gated code with a live requirement; disaster-recovery scaffolding with a named owner.

## 4. Duplicate Authority

- **Definition:** Two or more live owners for the same business concept or decision.
- **Observable indicators:** Parallel models/services/fields/routes/flags answering the same question; divergent answers at runtime.
- **Evidence required:** Both authorities cited (`path:line` each) + divergent or potentially divergent behavior proof + producer/consumer map per authority.
- **Common false positives:** Read replicas/views of one writer; migration doubles with an explicit, time-boxed Owner requirement.

## 5. Overengineering

- **Definition:** Generality, configurability, or layering with no current requirement driving it.
- **Observable indicators:** Speculative abstractions, unused extension points, config for a single hardcoded reality.
- **Evidence required:** The speculative mechanism cited + proof no current consumer/requirement exercises it + simpler canonical alternative stated.
- **Common false positives:** Genuinely required extensibility (payments, auth) with a cited current requirement.

## 6. Dead Code / Zombie Code

- **Definition:** Code alive in the tree that no longer represents current truth (unreachable, unreferenced, or behind removed concepts) — including delegating shims that only forward to a new authority.
- **Observable indicators:** No live callers; providers for deleted concepts; forward-only services; tests preserving rejected contracts.
- **Evidence required:** Reference/dead-path search (commands + outputs) + confirmation no runtime/config/dynamic caller exists + classification as OBSOLETE with removal manifest scope.
- **Common false positives:** Dynamically invoked handlers (routes, DI, reflection) — verify before declaring dead; debug-only tooling with a named purpose.

## 7. Tight Coupling

- **Definition:** A consumer depends on a producer's internals such that independent change is impossible without joint edits.
- **Observable indicators:** Rippling edits across layers for single-concept changes; internal types leaking across boundaries.
- **Evidence required:** Change-impact demonstration (one canonical change → forced edits in unrelated owners, with diffs) or contract/internal leakage refs.
- **Common false positives:** Legitimate domain cohesion inside one bounded authority; expected layering cost of a real cross-cutting change.

## 8. Circular Dependency

- **Definition:** Two or more units mutually depend on each other, preventing independent reasoning, testing, or initialization.
- **Observable indicators:** Import/build cycles; init-order hacks; mutual mocking in tests.
- **Evidence required:** Cycle output from tooling or import-chain refs (`A → B → A`) + demonstrated consequence (build/test/init failure or forced co-change).
- **Common false positives:** Test-only cycles; same-package co-location that tooling reports but runtime never exercises.

## 9. Misplaced Responsibility

- **Definition:** Logic owned by a layer/unit that is not its canonical authority (e.g., pricing in UI, auth in presentation).
- **Observable indicators:** Business decisions made where they cannot be enforced, audited, or secured.
- **Evidence required:** The misplaced logic cited + statement of the correct canonical authority + proof of consequence (unenforceable invariant, duplicated enforcement, security/data risk).
- **Common false positives:** Display formatting vs. decision logic; client-side validation mirroring (not replacing) server authority.

## 10. Excessive Indirection

- **Definition:** Pass-through layers (proxy, delegating repository/service, adapter chain) adding no independent responsibility.
- **Observable indicators:** Forward-only methods; layers whose removal changes nothing observable.
- **Evidence required:** Call chain showing zero added responsibility per layer + removal/merge reasoning + consumer list that converges cleanly.
- **Common false positives:** Seams required for testing/security/transaction boundaries with a stated responsibility.

## 11. Shotgun Surgery

- **Definition:** One conceptual change forces small edits scattered across many units.
- **Observable indicators:** Recurring multi-file diffs for single-concept changes; missed spots causing bugs.
- **Evidence required:** Two or more example diffs (or one diff + history) showing scatter for one concept + statement of the missing single authority.
- **Common false positives:** Legitimate cross-cutting migrations (renames, framework upgrades) executed once.

## 12. Feature Envy

- **Definition:** A unit obsessively consumes another unit's internals instead of asking it to act.
- **Observable indicators:** Method mostly dereferencing foreign state; duplicated foreign invariants locally.
- **Evidence required:** Method cited with foreign-access ratio + the behavior that should move + consequence (duplicated invariant or breakage on internal change).
- **Common false positives:** Mappers/serializers (their job is projection); reporting queries over a stable contract.

## 13. Primitive Obsession

- **Definition:** Core domain concepts modeled as raw primitives, so invariants cannot be enforced at the authority.
- **Observable indicators:** Money/identity/status as bare strings/ints with validation scattered at call sites.
- **Evidence required:** Scattered-validation refs (≥2 call sites enforcing the same invariant differently or not at all) + an actual divergence or violation risk demonstrated.
- **Common false positives:** Primitives at system boundaries (wire JSON, config) with validated domain types inside.

## 14. State Explosion

- **Definition:** Unbounded or implicit state combinations no authority enumerates or guards.
- **Observable indicators:** Boolean-flag matrices; lifecycle states reachable that no invariant allows.
- **Evidence required:** State-transition map showing unguarded/illegal combinations + reachable proof (test or runtime) of a forbidden state.
- **Common false positives:** Large but fully enumerated and guarded state machines.

## 15. Leaky Abstraction

- **Definition:** An abstraction forcing consumers to handle the underlying layer's details/failures.
- **Observable indicators:** Storage/network/DB specifics surfacing in UI or domain signatures; error types leaking upward un-translated.
- **Evidence required:** Leak site cited (consumer forced to know internals) + the abstraction contract it violates + consumer-side workaround proof.
- **Common false positives:** Deliberate transparency (observability, explicit error contracts) documented as design.

## 16. Unnecessary Abstraction

- **Definition:** An abstraction with exactly one meaningful implementation and no current second case.
- **Observable indicators:** Interface → single implementation with no test seam, no swapping requirement.
- **Evidence required:** Interface + sole-implementation refs + absence of current swapping/mocking/substitution requirement.
- **Common false positives:** Stability seams at volatile boundaries (clock, IO, payments) with a stated reason.

## 17. Duplicate Business Logic

- **Definition:** The same business rule implemented in two or more places that can diverge (distinct from Duplicate Authority, which is about ownership).
- **Observable indicators:** Same rule in backend + mobile/admin/web, or in two services, with independent edits.
- **Evidence required:** Both implementations cited + behavioral divergence proof (or edit-history showing independent drift) + canonical home proposed.
- **Common false positives:** Mirrored validation where server remains the single enforcement authority.

## 18. Unnecessary Compatibility Layers

- **Definition:** Adapters, aliases, fallbacks, dual-read/dual-write paths, or version bridges kept without an explicit current requirement.
- **Observable indicators:** Legacy endpoints/fields/routes still served; shims whose only purpose is preserving a rejected design.
- **Evidence required:** Shim/fallback cited + proof the old contract has no legitimate current consumer + absence of explicit Owner compatibility requirement.
- **Common false positives:** Compatibility with an explicit, current, time-boxed Owner requirement (cite it).

## 19. Dependency Direction Violations

- **Definition:** Dependencies point against the canonical architecture (e.g., domain → infrastructure, canonical ← legacy).
- **Observable indicators:** Inner layers importing outer layers; canonical modules depending on rejected-design modules.
- **Evidence required:** Import graph refs showing the violating edge + the canonical direction statement it breaks + consequence (testability, layering, resurrection risk).
- **Common false positives:** Build-tooling or test-only edges; language/framework-mandated entry wiring documented as such.

---

## Usage Notes

- Cite category + indicators + required evidence in the registry `Category` and `Evidence` fields.
- If indicators exist but required evidence cannot be produced, record as `INCOMPLETE` investigation or `AMBIGUOUS` — never as `CONFIRMED`.
- Severity still follows `cara-kerja.md` §7, not the category name: a God Object with no behavioral consequence is P2 at most; a Duplicate Authority touching money/authorization is P0/P1.
