# HiShumi Cross-Session Handoff Standard — Reusable Template

**Authority:** Implements `cara-kerja.md` §17, `HISHUMI_CLEANUP_FIRST.md` §15, and Program Control Document §E.
**Purpose:** Every implementation session leaves enough structured state that the next session continues without repeating completed investigations. Mental state must not live only in chat.
**Usage:** Copy the template below into a dated handoff file (e.g., `docs/engineering/handoffs/YYYY-MM-DD-<scope>.md`) or into the session's closing report. Fill every field; `None` is a valid factual answer, omission is not.

Cross-references: program state in `docs/engineering/ARCHITECTURE_HEALTH_PROGRAM.md`, findings in `docs/engineering/ARCHITECTURE_ISSUE_REGISTRY.md`.

---

## Template

```markdown
# Session Handoff — <YYYY-MM-DD> — <Scope / Issue ID>

## 1. Program status

- Phase: <0 Foundation | 1 Mapping | 2 Assessment | 3 Classification | 4 Refactoring | 5 Convergence | 6 Final Review>
- Registry counts at handoff: confirmed=<N> closed=<N> deferred=<N> unresolved=<N>

## 2. Session identifier

- Date / chat / agent: <...>
- Baseline commit: <sha + `git status --short --branch` output>

## 3. Active scope

- Issue ID + title: <ARC-XXX-NNN — title, or `None — no active scope`>
- Objective (one sentence): <...>
- Canonical truth / invariant: <...>
- Forbidden design: <...>

## 4. Completed work

- <bullet list of what was actually done this session>

## 5. Evidence

- Root cause / authority analysis: <producer, consumer, contract, impacted paths, or `N/A`>
- Commands + results: <exact commands, key outputs, PASS/FAIL per command>
- Residue search: <patterns run, results, or `not applicable + why`>

## 6. Files changed

- <path> — <what changed and why>
- Diff summary: <`git diff --stat` output or `no changes`>

## 7. New findings (registry IDs or IDENTIFIED candidates)

- <ARC-XXX-NNN — one-line description + severity rationale, or `None`>

## 8. Deferred findings

- <description + reason + re-entry trigger, or `None`>

## 9. Owner decisions

- Needed: <question + Facts → Risks → Options → Recommendation, or `None`>
- Received: <verbatim decision + date, or `None pending`>

## 10. Unresolved issues

- <blocker + what evidence is still missing, or `None`>

## 11. Next action

- One next priority only: <issue ID + concrete first step>
- Explicit non-goals: <what the next session must NOT touch>

## 12. Protected areas (do not touch without trigger)

- <paths / domains locked as CLOSED, or `None declared`>

## 13. Git status

- Branch / ahead-behind: <...>
- Working tree: <clean | modified files listed>
- Unpushed / uncommitted notes: <...>

## 14. Scope status

- Status: <OPEN | VERIFYING | CLOSED — CANONICAL DESIGN LOCKED | DEFERRED | UNRESOLVED>
- If CLOSED: canonical authority=<...>, forbidden=<...>, removal manifest ref=<...>, positive proof=<...>, negative proof=<...>
```

---

## Rules

1. One handoff per closed or paused scope; never batch unrelated scopes into one handoff.
2. Sections 11–13 must always be filled — a handoff without an explicit next action, protected areas, and Git status is incomplete.
3. Claims (`PASS`, `clean`, `no competing authority`, `safe to delete`) require §5 evidence; otherwise mark `UNPROVEN`.
4. Out-of-scope findings discovered mid-session are recorded in §7 with registry IDs, never silently fixed inside the active scope (P0/P1-blocker escalation excepted, with approval noted in §9).
5. The next session's first step is to read this handoff + the registry + the current codebase, then verify — not to re-audit settled facts.
