# ADR-005: Harness-neutral project storage

**Status**: Accepted

**Date**: 2026-09-09

## Context

Compound Agent supports multiple coding harnesses, but its persistent lessons were
stored below `.claude/`. That made shared memory appear owned by one harness and caused
Codex-only setup to create unrelated Claude directories. Moving data also risks
silently splitting history when both old and new stores exist.

## Decision

- The canonical lesson source is `.compound-agent/lessons/index.jsonl`.
- Synthesized CCT patterns live beside it at
  `.compound-agent/lessons/cct-patterns.jsonl`.
- Rebuildable indexes and other cache data live in `.compound-agent/.cache/`.
- When the canonical store is absent, runtime commands use an existing
  `.claude/lessons/` store for compatibility.
- Setup migrates the legacy lessons directory byte-for-byte when the canonical store
  is absent. When both stores exist, setup fails before installing harness assets;
  users must reconcile the data explicitly.
- Uninstall preserves lesson and CCT-pattern JSONL in both locations, while disposable
  cache and runtime artifacts may be removed.
- Managed storage paths reject symbolic-link components, and the complete legacy
  lessons tree is checked before migration begins.

## Consequences

Persistent memory is shared across harnesses without creating a harness-specific
directory. Existing projects remain usable before setup is rerun, and migration cannot
silently overwrite or choose between divergent histories. The fail-closed conflict
case requires a one-time manual reconciliation, while cache relocation costs only a
rebuild.

## Alternatives Considered

Keeping `.claude/lessons/` would preserve paths but make Codex support depend on Claude
layout. Automatically merging or preferring one of two stores was rejected because
JSONL order, duplicate IDs, and divergent CCT patterns require an explicit user choice.
