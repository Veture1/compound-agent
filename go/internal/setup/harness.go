package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nathandelacretaz/compound-agent/internal/setup/templates"
	"github.com/nathandelacretaz/compound-agent/internal/util"
)

// HarnessTarget names an install target for `ca setup --harness`.
type HarnessTarget string

const (
	HarnessClaude HarnessTarget = "claude"
	HarnessCodex  HarnessTarget = "codex"
	HarnessGoose  HarnessTarget = "goose"
	HarnessAgy    HarnessTarget = "agy"
)

// validHarnessTargets lists the canonical accepted --harness values in stable
// order. The legacy gemini and antigravity names are accepted as deprecated
// aliases (see ParseHarnessTargets) but are not part of the canonical set.
var validHarnessTargets = []HarnessTarget{HarnessClaude, HarnessCodex, HarnessAgy, HarnessGoose}

// deprecatedHarnessAliases maps legacy --harness names to their canonical
// replacement. The standalone gemini CLI has been removed and the antigravity
// groundwork target folded into agy, so both normalize to agy.
var deprecatedHarnessAliases = map[HarnessTarget]HarnessTarget{
	"gemini":      HarnessAgy,
	"antigravity": HarnessAgy,
}

// ParseHarnessTargets parses comma-separated and/or repeated --harness values
// into a deduped, order-preserving slice of targets. Empty input returns no
// targets (the caller then performs the default Claude install). Unknown values
// produce an error that names the bad value and lists the valid set, before any
// filesystem writes occur.
//
// The legacy gemini and antigravity names are still accepted: they normalize to
// agy and each surfaces a deprecation warning in the returned warnings slice so
// the caller can thread it into the install result.
func ParseHarnessTargets(raw []string) ([]HarnessTarget, []string, error) {
	var out []HarnessTarget
	var warnings []string
	seen := make(map[HarnessTarget]bool)
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			name := strings.TrimSpace(part)
			if name == "" {
				continue
			}
			target := HarnessTarget(strings.ToLower(name))
			if canonical, deprecated := deprecatedHarnessAliases[target]; deprecated {
				warnings = append(warnings, fmt.Sprintf(
					"--harness %q is deprecated; using %q instead", name, canonical))
				target = canonical
			} else if !isValidHarness(target) {
				return nil, nil, fmt.Errorf(
					"unknown --harness target %q (valid: %s)",
					name, harnessTargetList())
			}
			if !seen[target] {
				seen[target] = true
				out = append(out, target)
			}
		}
	}
	return out, warnings, nil
}

// isValidHarness reports whether target is a known install target.
func isValidHarness(target HarnessTarget) bool {
	for _, v := range validHarnessTargets {
		if v == target {
			return true
		}
	}
	return false
}

// harnessTargetList returns a comma-separated list of valid target names.
func harnessTargetList() string {
	names := make([]string, len(validHarnessTargets))
	for i, v := range validHarnessTargets {
		names[i] = string(v)
	}
	return strings.Join(names, ", ")
}

// installGoose installs compound's primitives into a Goose target: the hooks
// manifest at ~/.agents/plugins/compound/hooks/hooks.json (BIN substituted), the
// .goosehints memory file, and the compound-cook-it recipe. Idempotent.
func installGoose(repoRoot, binaryPath string, result *InitResult) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve home dir: %w", err)
	}

	hooksDir := filepath.Join(home, ".agents", "plugins", "compound", "hooks")
	if err := os.MkdirAll(hooksDir, 0755); err != nil {
		return fmt.Errorf("mkdir goose hooks dir: %w", err)
	}
	bin := binaryPath
	if bin == "" {
		bin = "npx ca"
		result.Warnings = append(result.Warnings,
			"goose hooks wired to 'npx ca' because no ca binary path was resolved; "+
				"the hooks require 'ca' to be on PATH at hook time. Re-run after installing the ca binary to pin the absolute path.")
	} else {
		bin = util.ShellEscape(bin)
	}
	hooks := strings.ReplaceAll(templates.GooseHooksJSON(), "{{BIN}}", bin)
	if err := reconcileHarnessFile(filepath.Join(hooksDir, "hooks.json"), hooks, result); err != nil {
		return err
	}

	if err := reconcileHarnessFile(filepath.Join(repoRoot, ".goosehints"), templates.GooseHints(), result); err != nil {
		return err
	}
	return installGooseRecipes(repoRoot, result)
}

func installGooseRecipes(repoRoot string, result *InitResult) error {
	recipeDir := filepath.Join(repoRoot, ".goose", "recipes")
	if err := os.MkdirAll(recipeDir, 0755); err != nil {
		return fmt.Errorf("mkdir goose recipes dir: %w", err)
	}
	if err := reconcileHarnessFile(filepath.Join(recipeDir, "compound-cook-it.yaml"), templates.GooseRecipe(), result); err != nil {
		return err
	}
	if err := reconcileHarnessFile(filepath.Join(recipeDir, "compound-review.yaml"), templates.GooseReviewRecipe(), result); err != nil {
		return err
	}
	// Reviewer subrecipes for the open-model review fleet. The per-recipe model
	// pin placeholders default to empty at install (inherit from the parent
	// recipe / env); the loop substitutes a concrete review model when wiring
	// `--reviewers` for `--implementer goose`.
	for name, body := range templates.GooseReviewSubrecipes() {
		sub := substituteReviewModel(body, "", "")
		if err := reconcileHarnessFile(filepath.Join(recipeDir, name), sub, result); err != nil {
			return err
		}
	}
	return nil
}

// substituteReviewModel replaces the reviewer subrecipe model-pin placeholders
// with the given provider and model. Empty values mean "inherit" (the recipe
// settings default to empty, like the parent's goose_provider/goose_model).
func substituteReviewModel(body, provider, model string) string {
	body = strings.ReplaceAll(body, "{{REVIEW_PROVIDER}}", provider)
	return strings.ReplaceAll(body, "{{REVIEW_MODEL}}", model)
}

// installCodex installs Codex-native hooks and templates. The minimal profile
// installs the shared AGENTS.md interface and project config; workflow and full
// additionally install the native agent fleet and Compound skills. Hooks are
// controlled independently by SkipHooks. Existing shared hooks are merged;
// filename collisions for templates fail closed instead of overwriting user
// configuration.
func installCodex(repoRoot string, opts InitOptions, result *InitResult) error {
	if !opts.SkipTemplates {
		if opts.Profile == ProfileMinimal && opts.ConfirmPrune {
			if err := pruneCodexWorkflow(repoRoot, result); err != nil {
				return err
			}
		}
		if err := installCodexBaseTemplates(repoRoot, result); err != nil {
			return err
		}
		if profileIncludes(ProfileWorkflow, opts.Profile) {
			if err := installCodexWorkflowTemplates(repoRoot, result); err != nil {
				return err
			}
		}
	}

	if !opts.SkipHooks {
		if err := installCodexHooks(repoRoot, opts.BinaryPath, result); err != nil {
			return err
		}
	}
	return nil
}

func installCodexBaseTemplates(repoRoot string, result *InitResult) error {
	updated, err := UpdateAgentsMd(repoRoot)
	if err != nil {
		return fmt.Errorf("update AGENTS.md: %w", err)
	}
	result.AgentsMdUpdated = result.AgentsMdUpdated || updated

	rel := filepath.Join(".codex", "config.toml")
	created, err := writeCodexTemplate(repoRoot, rel, templates.CodexConfig())
	if err != nil {
		return fmt.Errorf("install Codex config: %w", err)
	}
	if created {
		result.FilesCreated = append(result.FilesCreated, filepath.Join(repoRoot, rel))
	}
	return nil
}

func installCodexWorkflowTemplates(repoRoot string, result *InitResult) error {
	for name, content := range templates.CodexAgentTemplates() {
		rel := filepath.Join(".codex", "agents", name)
		created, err := writeCodexTemplate(repoRoot, rel, content)
		if err != nil {
			return fmt.Errorf("install Codex agent %s: %w", name, err)
		}
		if created {
			result.AgentsInstalled++
		}
	}

	for name, content := range templates.CodexSkillTemplates() {
		rel := filepath.Join(".agents", "skills", name, "SKILL.md")
		created, err := writeCodexTemplate(repoRoot, rel, content)
		if err != nil {
			return fmt.Errorf("install Codex skill %s: %w", name, err)
		}
		if created {
			result.SkillsInstalled++
		}
	}
	return nil
}

//nolint:cyclop // Hook installation handles shared-file create, merge, and no-op paths.
func installCodexHooks(repoRoot, binaryPath string, result *InitResult) error {
	hooks := renderCodexHooks(binaryPath)
	hooksPath := filepath.Join(repoRoot, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(hooksPath), 0755); err != nil {
		return fmt.Errorf("mkdir Codex hooks dir: %w", err)
	}
	existing, err := os.ReadFile(hooksPath)
	created := errors.Is(err, os.ErrNotExist)
	if err != nil && !created {
		return fmt.Errorf("read Codex hooks.json: %w", err)
	}
	updated := false
	var content []byte
	if created {
		content, _, err = mergeCodexHooks([]byte("{}"), hooks)
		if err != nil {
			return fmt.Errorf("render Codex hooks.json: %w", err)
		}
	} else {
		content, updated, err = mergeCodexHooks(existing, hooks)
		if err != nil {
			return fmt.Errorf("merge Codex hooks.json: %w", err)
		}
	}
	if created || updated {
		if err := writeFileAtomic(hooksPath, content, 0o644); err != nil {
			return fmt.Errorf("write Codex hooks.json: %w", err)
		}
	}
	if created {
		result.FilesCreated = append(result.FilesCreated, hooksPath)
	}
	result.HooksInstalled = true
	result.HooksUpgraded = result.HooksUpgraded || updated
	return nil
}

// powerShellEscape quotes a command path as a PowerShell single-quoted string.
func powerShellEscape(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

// jsonStringContent escapes a value for interpolation inside a JSON string.
func jsonStringContent(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded[1 : len(encoded)-1])
}

// installAgy installs the agy (Antigravity CLI) target: it writes the compound
// protocol section into AGENTS.md (agy's native memory file). The section carries
// its own marker block so it coexists with the shared lesson section that
// codex/claude write to AGENTS.md. Re-runs reconcile the managed block: when it is
// already present it is replaced if the template changed (so repos upgrading from
// the old antigravity groundwork section pick up the current protocol) and left
// untouched when identical. agy is the functional loop engine that replaces the
// removed standalone gemini CLI.
func installAgy(repoRoot string, result *InitResult) error {
	agentsPath := filepath.Join(repoRoot, "AGENTS.md")
	section := templates.AgyMemory()

	existing, err := os.ReadFile(agentsPath)
	if err == nil {
		content := string(existing)
		start := strings.Index(content, templates.AntigravityStartMarker)
		end := strings.Index(content, templates.AntigravityEndMarker)
		if start != -1 && end != -1 && end > start {
			end += len(templates.AntigravityEndMarker)
			updated := content[:start] + strings.TrimSpace(section) + content[end:]
			if updated == content {
				return nil // Managed block already current.
			}
			return os.WriteFile(agentsPath, []byte(updated), 0644)
		}
		updated := strings.TrimRight(content, "\n") + "\n\n" + section
		return os.WriteFile(agentsPath, []byte(updated), 0644)
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("read AGENTS.md: %w", err)
	}
	result.FilesCreated = append(result.FilesCreated, agentsPath)
	return os.WriteFile(agentsPath, []byte(section), 0644)
}

// reconcileHarnessFile writes content to path (creating or updating) and records
// a created file in result. Idempotent via reconcileFile.
func reconcileHarnessFile(path, content string, result *InitResult) error {
	created, _, err := reconcileFile(path, content)
	if err != nil {
		return err
	}
	if created {
		result.FilesCreated = append(result.FilesCreated, path)
	}
	return nil
}
