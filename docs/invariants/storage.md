# Storage Module Invariants

## Project Layout Resolution

### Data invariants

```
D1: Canonical lessons path is .compound-agent/lessons/index.jsonl
D2: Canonical CCT patterns path is .compound-agent/lessons/cct-patterns.jsonl
D3: Canonical rebuildable cache root is .compound-agent/.cache
D4: Resolved project paths are absolute and rooted in the selected repository
```

### Safety properties

```
S1: A fresh repository never creates .claude solely to store Compound Agent data
S2: If canonical lessons are absent and a legacy .claude/lessons/index.jsonl exists,
    reads and writes stay on that legacy store until migration
S3: Runtime resolution never splits a read and its subsequent write across stores
S4: Setup migrates legacy lesson and CCT-pattern JSONL byte-for-byte when canonical
    storage is absent
S5: If canonical and legacy lesson stores both exist, setup fails before installing
    harness assets and does not modify either store
S6: Uninstall preserves lesson and CCT-pattern JSONL in both supported locations
```

### Liveness properties

```
L1: Fresh initialization creates the canonical lessons directory and index.jsonl
L2: Successful legacy migration removes the obsolete legacy lessons directory
L3: A missing or stale cache can be rebuilt from canonical JSONL
```

## JSONL Storage

### Data invariants

```
D1: Each non-empty line is a complete JSON object that validates as a memory item
D2: IDs and timestamps satisfy the memory schema
D3: Last-write-wins resolution is deterministic for repeated IDs
```

### Safety properties

```
S1: CLI writes append records; users and agents never edit JSONL directly
S2: Invalid or deleted items are excluded from normal retrieval but remain auditable
S3: An empty or missing resolved file represents an empty store, not corruption
```

## SQLite Storage

### Data invariants

```
D1: lessons.id is unique and non-null
D2: FTS5 rows and cached embeddings correspond to the resolved JSONL source
D3: SQLite is derived state, never the source of truth
```

### Safety and liveness properties

```
S1: Database corruption or removal cannot destroy lessons or CCT patterns
S2: Queries use parameterized statements
L1: Opening the repository database creates schema and cache directories as needed
L2: Rebuild reflects all current records from the resolved JSONL store
```
