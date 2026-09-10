---
version: "1.7.4"
last-updated: "2026-03-11"
summary: "Overview and getting started guide for compound-agent"
---

# Compound Agent

A harness-neutral learning system that captures, indexes, and retrieves lessons learned during development sessions -- so the same mistakes are not repeated.

---

## What is compound-agent?

Compound-agent is a Go CLI with native Claude Code and Codex integrations. When an
agent is corrected or discovers a useful pattern, that knowledge is stored as a
**memory item** in `.compound-agent/lessons/index.jsonl`. Future sessions search this
memory before planning and implementing.

The system uses:

- **JSONL storage** (`.compound-agent/lessons/index.jsonl`) as the git-tracked source of truth
- **CCT pattern storage** (`.compound-agent/lessons/cct-patterns.jsonl`) alongside lessons and tracked by git
- **SQLite + FTS5** (`.compound-agent/.cache/lessons.sqlite`) as a rebuildable search index
- **Semantic embeddings** (ca-embed Rust daemon with local model) for vector similarity search
- **Native harness hooks** to inject relevant memory into supported coding agents

Memory items have four types: `lesson`, `solution`, `pattern`, and `preference`. Each has a trigger, an insight, tags, severity, and optional citations.

---

## Quick start

```bash
# Initialize in your project:
ca init

# Full setup:
ca setup

# Install for specific harnesses (default is claude):
ca setup --harness codex,agy

# Verify installation:
ca doctor
```

`setup --harness` accepts `claude`, `codex`, `agy`, and `goose` (comma-separated
and/or repeatable). The Codex target installs `.codex/hooks.json`, six
`.codex/agents/*.toml` role definitions, and six `.agents/skills/*/SKILL.md`
workflows. The `agy` target writes a compound protocol section to `AGENTS.md` for the
Antigravity CLI (`agy`), the functional loop engine that replaces the standalone
gemini CLI. The deprecated `gemini` and `antigravity` aliases still resolve to `agy`
with a warning.

### What `init` does

1. Creates `.compound-agent/lessons/` and an empty `index.jsonl`
2. Updates `AGENTS.md` with a compound-agent section
3. Adds a reference to `.claude/CLAUDE.md`
4. Creates `.claude/plugin.json` manifest
5. Installs agent templates, workflow commands, phase skills, and agent role skills
6. Installs a git pre-commit hook (lesson capture reminder)
7. Installs hooks and workflow assets for the selected harnesses
8. For pnpm projects: auto-configures `onlyBuiltDependencies` for native addons

`setup` does everything `init` does. The embedding model is managed separately by the embed daemon.

---

## Running epics

Each epic's spec lives as a file at `docs/specs/<epic-id>-<slug>.md` -- the single source of truth that every workflow phase reads. The beads epic description holds only a pointer stub to that file.

To build epics autonomously:

- `ca loop --implementer <name>` runs an epic loop via `claude` (default), `goose` (open/local models), `codex` (gpt-5.5-codex), or `agy` (gemini-3.1-pro).
- The architect offers two implementation modes at its Launch gate: a detached infinity loop (`ca loop` in a `screen` session) for long unattended runs, or live orchestration (the architect drives epics through cook-it in-session, sequentially and autonomously).

---

## Directory structure

```
.compound-agent/
  lessons/
    index.jsonl                # Memory items (git-tracked source of truth)
    cct-patterns.jsonl         # Synthesized patterns (git-tracked, created on demand)
  .cache/
    lessons.sqlite             # Rebuildable search index (.gitignore)
.claude/                       # Claude Code integration (when selected)
  CLAUDE.md                    # Project instructions (always loaded)
  compound-agent.json          # Config (created by `ca reviewer enable`)
  settings.json                # Claude Code hooks
  plugin.json                  # Plugin manifest
  agents/compound/             # Subagent definitions
  commands/compound/           # Slash commands (spec-dev, plan, work, review, compound, cook-it, agentic-audit, agentic-setup)
  skills/compound/             # Phase skills + agent role skills
.codex/                        # Codex integration (when selected)
  config.toml
  hooks.json
  agents/                      # Six native agent roles
.agents/skills/                # Six native Compound workflow skills for Codex
docs/compound/
  research/                    # PhD-level research docs for agent knowledge
```

For backward compatibility, commands use an existing `.claude/lessons/` store when
the canonical store is absent. Setup migrates that legacy directory byte-for-byte to
`.compound-agent/lessons/`. If both locations contain a store, setup fails before
installing harness assets; reconcile the two stores explicitly and rerun setup.
Uninstall preserves lesson and CCT-pattern JSONL in either location while removing
generated integration, cache, and runtime files.

---

## Quick reference

| Task | Command |
|------|---------|
| Capture a lesson | `ca learn "insight" --trigger "what happened"` |
| Search memory | `ca search "keywords"` |
| Search docs knowledge | `ca knowledge "query"` |
| Check plan against memory | `ca check-plan --plan "description"` |
| View stats | `ca stats` |
| Run full workflow | `/compound:cook-it <epic-id>` |
| Health check | `ca doctor` |

---

## Further reading

- [WORKFLOW.md](WORKFLOW.md) -- The 5-phase development workflow and cook-it orchestrator
- [CLI_REFERENCE.md](CLI_REFERENCE.md) -- Complete CLI command reference
- [SKILLS.md](SKILLS.md) -- Phase skills and agent role skills
- [INTEGRATION.md](INTEGRATION.md) -- Memory system, hooks, beads, and agent guidance
