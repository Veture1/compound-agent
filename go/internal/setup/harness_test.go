package setup

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nathandelacretaz/compound-agent/internal/setup/templates"
)

// newHarnessRepo creates a tempdir repo with a .git marker and returns its path.
func newHarnessRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	return dir
}

func TestParseHarnessTargets_CommaRepeatDedupeUnknownEmpty(t *testing.T) {
	t.Parallel()

	// Empty input => no targets (caller defaults to claude full install).
	got, _, err := ParseHarnessTargets(nil)
	if err != nil {
		t.Fatalf("empty input errored: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("empty input expected no targets, got %v", got)
	}

	// Comma-separated single arg.
	got, _, err = ParseHarnessTargets([]string{"claude,agy"})
	if err != nil {
		t.Fatalf("comma input errored: %v", err)
	}
	if len(got) != 2 || got[0] != HarnessClaude || got[1] != HarnessAgy {
		t.Errorf("comma input expected [claude agy], got %v", got)
	}

	// Repeated flags plus dedupe (claude appears twice).
	got, _, err = ParseHarnessTargets([]string{"goose", "claude", "claude"})
	if err != nil {
		t.Fatalf("repeat input errored: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("repeat input expected dedup to 2 targets, got %v", got)
	}

	// Whitespace tolerance.
	got, _, err = ParseHarnessTargets([]string{" codex , agy "})
	if err != nil {
		t.Fatalf("whitespace input errored: %v", err)
	}
	if len(got) != 2 || got[0] != HarnessCodex || got[1] != HarnessAgy {
		t.Errorf("whitespace input expected [codex agy], got %v", got)
	}

	// Unknown target rejected with a clear, value-naming error.
	_, _, err = ParseHarnessTargets([]string{"claude,bogus"})
	if err == nil {
		t.Fatal("unknown target should error")
	}
	if !strings.Contains(err.Error(), "bogus") {
		t.Errorf("error should name the bad value, got: %v", err)
	}
	for _, valid := range []string{"claude", "codex", "agy", "goose"} {
		if !strings.Contains(err.Error(), valid) {
			t.Errorf("error should list valid value %q, got: %v", valid, err)
		}
	}

	// agy is the canonical functional harness target.
	got, _, err = ParseHarnessTargets([]string{"agy"})
	if err != nil {
		t.Fatalf("agy input errored: %v", err)
	}
	if len(got) != 1 || got[0] != HarnessAgy {
		t.Errorf("agy input expected [agy], got %v", got)
	}
}

// TestParseHarnessTargets_DeprecatedAliases verifies that the legacy gemini and
// antigravity names are still accepted but normalize to agy and emit a
// deprecation warning each.
func TestParseHarnessTargets_DeprecatedAliases(t *testing.T) {
	t.Parallel()

	for _, alias := range []string{"gemini", "antigravity"} {
		got, warnings, err := ParseHarnessTargets([]string{alias})
		if err != nil {
			t.Fatalf("%s alias errored: %v", alias, err)
		}
		if len(got) != 1 || got[0] != HarnessAgy {
			t.Errorf("%s alias expected to normalize to [agy], got %v", alias, got)
		}
		if len(warnings) == 0 {
			t.Fatalf("%s alias expected a deprecation warning", alias)
		}
		joined := strings.Join(warnings, "\n")
		if !strings.Contains(joined, alias) || !strings.Contains(joined, "agy") {
			t.Errorf("%s deprecation warning should name the alias and agy, got: %v", alias, warnings)
		}
	}

	// Both aliases plus the canonical name collapse to a single agy target.
	got, warnings, err := ParseHarnessTargets([]string{"gemini,antigravity,agy"})
	if err != nil {
		t.Fatalf("mixed alias input errored: %v", err)
	}
	if len(got) != 1 || got[0] != HarnessAgy {
		t.Errorf("mixed alias input expected dedupe to [agy], got %v", got)
	}
	if len(warnings) < 2 {
		t.Errorf("mixed alias input expected a warning per deprecated alias, got: %v", warnings)
	}
}

func TestSetup_NoHarnessFlag_ByteIdenticalToDefault(t *testing.T) {
	// Two repos: one with default install, one with explicit empty Targets.
	// The .claude tree must be byte-identical.
	a := newHarnessRepo(t)
	b := newHarnessRepo(t)

	opts := InitOptions{SkipHooks: true}
	if _, err := InitRepo(a, opts); err != nil {
		t.Fatalf("default InitRepo: %v", err)
	}
	optsEmpty := InitOptions{SkipHooks: true, Targets: nil}
	if _, err := InitRepo(b, optsEmpty); err != nil {
		t.Fatalf("empty-targets InitRepo: %v", err)
	}

	if diff := compareDirTrees(t, filepath.Join(a, ".claude"), filepath.Join(b, ".claude")); diff != "" {
		t.Errorf(".claude trees differ between default and empty Targets:\n%s", diff)
	}
}

func TestSetup_HarnessClaude_EqualsDefault(t *testing.T) {
	a := newHarnessRepo(t)
	b := newHarnessRepo(t)

	if _, err := InitRepo(a, InitOptions{SkipHooks: true}); err != nil {
		t.Fatalf("default InitRepo: %v", err)
	}
	if _, err := InitRepo(b, InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessClaude}}); err != nil {
		t.Fatalf("--harness claude InitRepo: %v", err)
	}

	if diff := compareDirTrees(t, filepath.Join(a, ".claude"), filepath.Join(b, ".claude")); diff != "" {
		t.Errorf("--harness claude differs from default:\n%s", diff)
	}
}

func TestSetup_HarnessGoose_InstallsGooseOnly(t *testing.T) {
	dir := newHarnessRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	res, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessGoose}})
	if err != nil {
		t.Fatalf("--harness goose InitRepo: %v", err)
	}

	// Goose assets installed under HOME/.agents/plugins/compound/.
	hooksPath := filepath.Join(home, ".agents", "plugins", "compound", "hooks", "hooks.json")
	if _, err := os.Stat(hooksPath); err != nil {
		t.Errorf("expected goose hooks.json at %s: %v", hooksPath, err)
	}
	hintsPath := filepath.Join(dir, ".goosehints")
	if _, err := os.Stat(hintsPath); err != nil {
		t.Errorf("expected .goosehints in repo: %v", err)
	}
	recipePath := filepath.Join(dir, ".goose", "recipes", "compound-cook-it.yaml")
	if _, err := os.Stat(recipePath); err != nil {
		t.Errorf("expected compound-cook-it recipe: %v", err)
	}
	reviewPath := filepath.Join(dir, ".goose", "recipes", "compound-review.yaml")
	if _, err := os.Stat(reviewPath); err != nil {
		t.Errorf("expected compound-review subrecipe: %v", err)
	}

	// The installed (post-substitution) files must still reference the workflow
	// primitives so the wiring cannot silently regress end-to-end.
	hints, err := os.ReadFile(hintsPath)
	if err != nil {
		t.Fatalf("read installed .goosehints: %v", err)
	}
	for _, prim := range []string{"ca search", "ca phase-check", "EPIC_COMPLETE"} {
		if !strings.Contains(string(hints), prim) {
			t.Errorf("installed .goosehints missing primitive reference %q", prim)
		}
	}
	recipe, err := os.ReadFile(recipePath)
	if err != nil {
		t.Fatalf("read installed compound-cook-it.yaml: %v", err)
	}
	for _, prim := range []string{"ca search", "ca phase-check", "EPIC_COMPLETE"} {
		if !strings.Contains(string(recipe), prim) {
			t.Errorf("installed compound-cook-it.yaml missing primitive reference %q", prim)
		}
	}

	// .claude must NOT be installed when claude is not a target.
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "compound")); err == nil {
		t.Error(".claude templates should not be installed for goose-only target")
	}

	if len(res.Targets) != 1 || res.Targets[0] != HarnessGoose {
		t.Errorf("result Targets expected [goose], got %v", res.Targets)
	}
}

func TestSetup_HarnessGoose_InstallsReviewFleetSubrecipes(t *testing.T) {
	dir := newHarnessRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	if _, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessGoose}}); err != nil {
		t.Fatalf("--harness goose InitRepo: %v", err)
	}

	recipeDir := filepath.Join(dir, ".goose", "recipes")
	// Parent plus three reviewer subrecipes must be installed.
	for _, name := range []string{
		"compound-review.yaml",
		"review-security.yaml",
		"review-correctness.yaml",
		"review-quality.yaml",
	} {
		p := filepath.Join(recipeDir, name)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("expected installed recipe %s: %v", name, err)
		}
		// Install-time placeholders must be fully substituted.
		for _, ph := range []string{"{{REVIEW_PROVIDER}}", "{{REVIEW_MODEL}}"} {
			if strings.Contains(string(data), ph) {
				t.Errorf("installed %s still has unsubstituted placeholder %s", name, ph)
			}
		}
	}

	// Subrecipes must retain their structured verdict and REVIEW markers post-install.
	sec, err := os.ReadFile(filepath.Join(recipeDir, "review-security.yaml"))
	if err != nil {
		t.Fatalf("read installed review-security.yaml: %v", err)
	}
	for _, want := range []string{"json_schema", "REVIEW_APPROVED", "REVIEW_CHANGES_REQUESTED", "diff_range"} {
		if !strings.Contains(string(sec), want) {
			t.Errorf("installed review-security.yaml missing %q", want)
		}
	}
}

func TestSetup_HarnessGoose_ReviewFleetIdempotent(t *testing.T) {
	dir := newHarnessRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	opts := InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessGoose}}
	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("first goose InitRepo: %v", err)
	}
	secPath := filepath.Join(dir, ".goose", "recipes", "review-security.yaml")
	first, err := os.ReadFile(secPath)
	if err != nil {
		t.Fatalf("read review-security.yaml: %v", err)
	}
	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("second goose InitRepo: %v", err)
	}
	second, err := os.ReadFile(secPath)
	if err != nil {
		t.Fatalf("read review-security.yaml (2nd): %v", err)
	}
	if string(first) != string(second) {
		t.Error("goose review-fleet install is not idempotent: review-security.yaml changed on second run")
	}
}

func TestSetup_HarnessGooseHooksJson_BlockingPhaseGate(t *testing.T) {
	dir := newHarnessRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	if _, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessGoose}}); err != nil {
		t.Fatalf("--harness goose InitRepo: %v", err)
	}

	hooksPath := filepath.Join(home, ".agents", "plugins", "compound", "hooks", "hooks.json")
	data, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("read goose hooks.json: %v", err)
	}
	content := string(data)
	// BIN must be substituted away (no raw placeholder left).
	if strings.Contains(content, "{{BIN}}") {
		t.Error("goose hooks.json still has unsubstituted {{BIN}} placeholder")
	}
	if !strings.Contains(content, "PreToolUse") {
		t.Error("goose hooks.json missing PreToolUse phase-gate")
	}
	if !strings.Contains(content, "exit 2") && !strings.Contains(content, `"decision":"block"`) {
		t.Error("goose PreToolUse must block via exit 2 or decision:block")
	}
	// R5: the matcher must target Goose's namespaced edit tool
	// developer__text_editor (the old Claude-only matcher would never fire under
	// real Goose), staying an unanchored alternation for custom-MCP edit tools.
	if !strings.Contains(content, `"matcher": "developer__text_editor|Edit|Write|str_replace|create_file|text_editor|str_replace_editor|write|edit"`) {
		t.Error("goose PreToolUse matcher must target developer__text_editor (namespaced) plus Claude-style and toolshim alternates")
	}
	// FIX-2: the reason must be JSON-escaped before being printf'd into the payload.
	// Decode the JSON so we assert against the shell that actually runs (the
	// installed file substitutes {{BIN}} but the PreToolUse command is unchanged).
	var manifest struct {
		Hooks struct {
			PreToolUse []struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("installed goose hooks.json is not valid JSON: %v", err)
	}
	if len(manifest.Hooks.PreToolUse) == 0 || len(manifest.Hooks.PreToolUse[0].Hooks) == 0 {
		t.Fatal("installed goose hooks.json has no PreToolUse command")
	}
	cmd := manifest.Hooks.PreToolUse[0].Hooks[0].Command
	if !strings.Contains(cmd, `s/\\/\\\\/g`) || !strings.Contains(cmd, `s/"/\\"/g`) {
		t.Errorf("goose PreToolUse must JSON-escape the reason before printf, got: %s", cmd)
	}
}

func TestSetup_HarnessGoose_WarnsNpxOnPathWhenNoBinary(t *testing.T) {
	// Empty BinaryPath => goose hooks fall back to literal `npx ca`, which
	// requires `ca` to be resolvable on PATH at hook time. That must surface a
	// warning so the user is not silently left with a broken hook command.
	dir := newHarnessRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	res, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Targets:   []HarnessTarget{HarnessGoose},
	})
	if err != nil {
		t.Fatalf("--harness goose InitRepo (no binary): %v", err)
	}
	if len(res.Warnings) == 0 {
		t.Fatal("expected a warning when goose installs with an empty BinaryPath")
	}
	joined := strings.Join(res.Warnings, "\n")
	if !strings.Contains(joined, "npx") || !strings.Contains(joined, "PATH") {
		t.Errorf("warning should mention the npx/PATH fallback, got: %v", res.Warnings)
	}

	// A resolved binary path must NOT warn.
	dir2 := newHarnessRepo(t)
	home2 := t.TempDir()
	t.Setenv("HOME", home2)
	res2, err := InitRepo(dir2, InitOptions{
		SkipHooks:  true,
		BinaryPath: "/usr/local/bin/ca",
		Targets:    []HarnessTarget{HarnessGoose},
	})
	if err != nil {
		t.Fatalf("--harness goose InitRepo (with binary): %v", err)
	}
	if len(res2.Warnings) != 0 {
		t.Errorf("resolved BinaryPath must not warn, got: %v", res2.Warnings)
	}
}

func TestSetup_HarnessCodex_InstallsCodexOnly(t *testing.T) {
	dir := newHarnessRepo(t)

	if _, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessCodex}}); err != nil {
		t.Fatalf("--harness codex InitRepo: %v", err)
	}

	// Codex reuses AGENTS.md plus a codex config.
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Errorf("expected AGENTS.md for codex target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".codex", "config.toml")); err != nil {
		t.Errorf("expected .codex/config.toml: %v", err)
	}
	// No .claude templates for codex-only.
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "compound")); err == nil {
		t.Error(".claude templates should not be installed for codex-only target")
	}
}

func TestSetup_HarnessCodexWorkflow_InstallsNativeAssets(t *testing.T) {
	dir := newHarnessRepo(t)
	binaryPath := filepath.Join(dir, "tools", "ca")

	if _, err := InitRepo(dir, InitOptions{
		BinaryPath: binaryPath,
		Profile:    ProfileWorkflow,
		Targets:    []HarnessTarget{HarnessCodex},
	}); err != nil {
		t.Fatalf("--harness codex workflow InitRepo: %v", err)
	}

	assets := []struct {
		path       string
		wantMarker string
	}{
		{path: filepath.Join(".codex", "hooks.json"), wantMarker: "SessionStart"},
		{path: filepath.Join(".codex", "agents", "implementation-reviewer.toml"), wantMarker: `name = "implementation_reviewer"`},
		{path: filepath.Join(".codex", "agents", "implementer.toml"), wantMarker: `name = "implementer"`},
		{path: filepath.Join(".codex", "agents", "invariant-designer.toml"), wantMarker: `name = "invariant_designer"`},
		{path: filepath.Join(".codex", "agents", "repo-analyst.toml"), wantMarker: `name = "repo_analyst"`},
		{path: filepath.Join(".codex", "agents", "security-reviewer.toml"), wantMarker: `name = "security_reviewer"`},
		{path: filepath.Join(".codex", "agents", "test-writer.toml"), wantMarker: `name = "test_writer"`},
		{path: filepath.Join(".agents", "skills", "compound-cook-it", "SKILL.md"), wantMarker: "name: compound-cook-it"},
		{path: filepath.Join(".agents", "skills", "compound-learn", "SKILL.md"), wantMarker: "name: compound-learn"},
		{path: filepath.Join(".agents", "skills", "compound-plan", "SKILL.md"), wantMarker: "name: compound-plan"},
		{path: filepath.Join(".agents", "skills", "compound-review", "SKILL.md"), wantMarker: "name: compound-review"},
		{path: filepath.Join(".agents", "skills", "compound-spec-dev", "SKILL.md"), wantMarker: "name: compound-spec-dev"},
		{path: filepath.Join(".agents", "skills", "compound-work", "SKILL.md"), wantMarker: "name: compound-work"},
	}
	for _, asset := range assets {
		t.Run(asset.path, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, asset.path))
			if err != nil {
				t.Fatalf("read installed Codex asset: %v", err)
			}
			if !strings.Contains(string(data), asset.wantMarker) {
				t.Errorf("installed Codex asset missing marker %q", asset.wantMarker)
			}
		})
	}

	hooksData, err := os.ReadFile(filepath.Join(dir, ".codex", "hooks.json"))
	if err != nil {
		t.Fatalf("read installed Codex hooks: %v", err)
	}
	var manifest struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command        string `json:"command"`
				CommandWindows string `json:"commandWindows"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(hooksData, &manifest); err != nil {
		t.Fatalf("installed Codex hooks are not valid JSON: %v", err)
	}
	for _, hookType := range []string{"SessionStart", "UserPromptSubmit"} {
		groups := manifest.Hooks[hookType]
		if len(groups) == 0 || len(groups[0].Hooks) == 0 {
			t.Fatalf("installed Codex hooks missing %s command", hookType)
		}
		for _, hook := range groups[0].Hooks {
			for field, command := range map[string]string{
				"command":        hook.Command,
				"commandWindows": hook.CommandWindows,
			} {
				if command == "" {
					continue
				}
				if !strings.Contains(command, binaryPath) {
					t.Errorf("%s %s does not use provided BinaryPath %q: %s", hookType, field, binaryPath, command)
				}
				if strings.Contains(command, "git rev-parse") || strings.Contains(command, "node ") {
					t.Errorf("%s %s retains repo-local node/bin/ca wiring: %s", hookType, field, command)
				}
			}
		}
	}
	if strings.Contains(string(hooksData), "{{BIN}}") {
		t.Error("installed Codex hooks retain an unsubstituted {{BIN}} placeholder")
	}

	for _, rel := range []string{
		filepath.Join(".claude", "commands", "compound"),
		filepath.Join(".claude", "agents", "compound"),
		filepath.Join(".claude", "skills", "compound"),
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
			t.Errorf("codex-only workflow install must not create Claude asset %s", rel)
		}
	}
}

func TestSetup_HarnessCodexWorkflow_IdempotentAndRejectsModifiedManagedAssets(t *testing.T) {
	dir := newHarnessRepo(t)
	opts := InitOptions{
		BinaryPath: filepath.Join(dir, "tools", "ca"),
		Profile:    ProfileWorkflow,
		Targets:    []HarnessTarget{HarnessCodex},
	}
	managedPaths := []string{
		filepath.Join(".codex", "hooks.json"),
		filepath.Join(".codex", "agents", "implementation-reviewer.toml"),
		filepath.Join(".codex", "agents", "implementer.toml"),
		filepath.Join(".codex", "agents", "invariant-designer.toml"),
		filepath.Join(".codex", "agents", "repo-analyst.toml"),
		filepath.Join(".codex", "agents", "security-reviewer.toml"),
		filepath.Join(".codex", "agents", "test-writer.toml"),
		filepath.Join(".agents", "skills", "compound-cook-it", "SKILL.md"),
		filepath.Join(".agents", "skills", "compound-learn", "SKILL.md"),
		filepath.Join(".agents", "skills", "compound-plan", "SKILL.md"),
		filepath.Join(".agents", "skills", "compound-review", "SKILL.md"),
		filepath.Join(".agents", "skills", "compound-spec-dev", "SKILL.md"),
		filepath.Join(".agents", "skills", "compound-work", "SKILL.md"),
	}

	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("first Codex workflow InitRepo: %v", err)
	}
	want := make(map[string][]byte, len(managedPaths))
	for _, rel := range managedPaths {
		data, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatalf("read first installed %s: %v", rel, err)
		}
		want[rel] = data
	}

	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("idempotent Codex workflow InitRepo: %v", err)
	}
	for _, rel := range managedPaths {
		got, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatalf("read idempotently installed %s: %v", rel, err)
		}
		if string(got) != string(want[rel]) {
			t.Errorf("managed Codex asset changed on no-op reinstall: %s", rel)
		}
	}

	modified := filepath.Join(dir, ".codex", "agents", "implementer.toml")
	if err := os.WriteFile(modified, []byte("user-owned content\n"), 0644); err != nil {
		t.Fatalf("modify managed asset: %v", err)
	}
	if _, err := InitRepo(dir, opts); err == nil {
		t.Fatal("Codex workflow setup must reject a modified managed asset")
	}
	got, err := os.ReadFile(modified)
	if err != nil {
		t.Fatalf("read modified asset: %v", err)
	}
	if string(got) != "user-owned content\n" {
		t.Fatalf("setup overwrote modified asset: %q", got)
	}
}

func TestSetup_HarnessCodex_MergesAndUninstallsOnlyManagedHooks(t *testing.T) {
	dir := newHarnessRepo(t)
	hooksPath := filepath.Join(dir, ".codex", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(hooksPath), 0o755); err != nil {
		t.Fatalf("mkdir .codex: %v", err)
	}
	custom := `{
  "custom": "keep",
  "hooks": {
    "SessionStart": [{"hooks": [{"type": "command", "command": "./security-check"}]}],
    "Stop": [{"hooks": [{"type": "command", "command": "./cleanup"}]}]
  }
}`
	if err := os.WriteFile(hooksPath, []byte(custom), 0o644); err != nil {
		t.Fatalf("seed custom hooks: %v", err)
	}

	if _, err := InitRepo(dir, InitOptions{
		BinaryPath: filepath.Join(dir, "bin", "ca"),
		Profile:    ProfileWorkflow,
		Targets:    []HarnessTarget{HarnessCodex},
	}); err != nil {
		t.Fatalf("install Codex hooks alongside custom hooks: %v", err)
	}
	installed, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("read merged hooks: %v", err)
	}
	for _, want := range []string{"./security-check", "./cleanup", "Loading Compound Agent memory"} {
		if !strings.Contains(string(installed), want) {
			t.Errorf("merged hooks missing %q", want)
		}
	}

	if _, err := Uninstall(dir, UninstallOptions{Mode: UninstallHooksOnly}); err != nil {
		t.Fatalf("uninstall managed Codex hooks: %v", err)
	}
	remaining, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("custom hooks file should remain: %v", err)
	}
	for _, want := range []string{"./security-check", "./cleanup", `"custom"`} {
		if !strings.Contains(string(remaining), want) {
			t.Errorf("uninstall removed custom hooks content %q", want)
		}
	}
	if strings.Contains(string(remaining), "Compound Agent memory") {
		t.Error("uninstall left managed Codex hooks")
	}
}

func TestSetup_HarnessCodex_PreservesCustomHookInManagedGroup(t *testing.T) {
	dir := newHarnessRepo(t)
	opts := InitOptions{
		BinaryPath: filepath.Join(dir, "bin", "ca"),
		Profile:    ProfileWorkflow,
		Targets:    []HarnessTarget{HarnessCodex},
	}
	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("install Codex hooks: %v", err)
	}
	hooksPath := filepath.Join(dir, ".codex", "hooks.json")
	data, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("read hooks: %v", err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("parse hooks: %v", err)
	}
	hooks := manifest["hooks"].(map[string]any)
	groups := hooks["SessionStart"].([]any)
	group := groups[0].(map[string]any)
	entries := group["hooks"].([]any)
	group["hooks"] = append(entries, map[string]any{
		"type":          "command",
		"command":       "./security-check",
		"statusMessage": "Custom security hook",
	}, map[string]any{
		"type":                   "command",
		"command":                "/custom/ca prime 2>/dev/null || true",
		"commandWindows":         "& C:\\custom\\ca.exe prime 2>$null; exit 0",
		"timeout":                20,
		"statusMessage":          "Loading Compound Agent memory",
		"additionalContextLimit": 6000,
	})
	updated, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal hooks: %v", err)
	}
	if err := os.WriteFile(hooksPath, append(updated, '\n'), 0o644); err != nil {
		t.Fatalf("write mixed hook group: %v", err)
	}

	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("reinstall with mixed hook group: %v", err)
	}
	data, err = os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("read reinstalled hooks: %v", err)
	}
	if strings.Count(string(data), "./security-check") != 1 {
		t.Fatalf("reinstall did not preserve custom hook exactly once: %s", data)
	}
	if _, err := Uninstall(dir, UninstallOptions{Mode: UninstallHooksOnly}); err != nil {
		t.Fatalf("uninstall managed hooks: %v", err)
	}
	data, err = os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("mixed hooks file should remain: %v", err)
	}
	if !strings.Contains(string(data), "./security-check") {
		t.Fatal("uninstall removed custom hook from managed group")
	}
	if !strings.Contains(string(data), "/custom/ca prime") {
		t.Fatal("uninstall removed an exact-looking custom hook without the ownership marker")
	}
	if strings.Contains(string(data), codexHookMarker) {
		t.Fatal("uninstall left a managed hook entry")
	}
}

func TestSetup_HarnessCodex_RejectsAgentsDirectoryBeforeStorageMutation(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "AGENTS.md"), 0o755); err != nil {
		t.Fatalf("seed AGENTS.md directory: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileMinimal,
		Targets:   []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("setup must reject an AGENTS.md directory")
	}
	if _, statErr := os.Lstat(filepath.Join(dir, ".compound-agent")); !os.IsNotExist(statErr) {
		t.Errorf("storage created before AGENTS.md collision was rejected: %v", statErr)
	}
}

func TestHasCodexHooks_RequiresBothManagedEvents(t *testing.T) {
	dir := newHarnessRepo(t)
	if _, err := InitRepo(dir, InitOptions{
		BinaryPath: filepath.Join(dir, "bin", "ca"),
		Profile:    ProfileWorkflow,
		Targets:    []HarnessTarget{HarnessCodex},
	}); err != nil {
		t.Fatalf("install Codex hooks: %v", err)
	}
	if !HasCodexHooks(dir) {
		t.Fatal("complete Codex hook manifest not recognized")
	}
	hooksPath := filepath.Join(dir, ".codex", "hooks.json")
	data, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	delete(manifest["hooks"].(map[string]any), "UserPromptSubmit")
	data, err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hooksPath, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if HasCodexHooks(dir) {
		t.Fatal("partial Codex hook manifest reported as complete")
	}
}

func TestSetup_HarnessCodex_RefusesUnresolvedHookBinary(t *testing.T) {
	dir := newHarnessRepo(t)
	_, err := InitRepo(dir, InitOptions{
		Profile: ProfileWorkflow,
		Targets: []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("Codex hooks must require a resolved binary path")
	}
	if !strings.Contains(err.Error(), "binary path") {
		t.Fatalf("error should identify missing binary path, got: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, ".codex", "hooks.json")); !os.IsNotExist(statErr) {
		t.Errorf("setup wrote hooks despite unresolved binary: %v", statErr)
	}
}

func TestSetup_HarnessCodex_RejectsCustomConfigWithoutOverwriting(t *testing.T) {
	dir := newHarnessRepo(t)
	configPath := filepath.Join(dir, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("mkdir .codex: %v", err)
	}
	want := []byte("approval_policy = \"never\"\n")
	if err := os.WriteFile(configPath, want, 0o644); err != nil {
		t.Fatalf("seed custom config: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileWorkflow,
		Targets:   []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("Codex setup must reject an unrelated config.toml")
	}
	got, readErr := os.ReadFile(configPath)
	if readErr != nil {
		t.Fatalf("read custom config: %v", readErr)
	}
	if string(got) != string(want) {
		t.Fatalf("custom config was overwritten: got %q", got)
	}
}

func TestSetup_HarnessCodex_RejectsSymlinkedManagedAncestor(t *testing.T) {
	dir := newHarnessRepo(t)
	external := t.TempDir()
	externalConfig := filepath.Join(external, "config.toml")
	want := []byte("approval_policy = \"never\"\n")
	if err := os.WriteFile(externalConfig, want, 0o644); err != nil {
		t.Fatalf("seed external config: %v", err)
	}
	if err := os.Symlink(external, filepath.Join(dir, ".codex")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileWorkflow,
		Targets:   []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("Codex setup must reject a symlinked managed ancestor")
	}
	if got, err := os.ReadFile(externalConfig); err != nil || string(got) != string(want) {
		t.Errorf("setup changed external config: data=%q err=%v", got, err)
	}
}

func TestSetup_HarnessCodexWorkflow_PropagatesManagedAssetWriteError(t *testing.T) {
	dir := newHarnessRepo(t)
	hooksPath := filepath.Join(dir, ".codex", "hooks.json")
	if err := os.MkdirAll(hooksPath, 0755); err != nil {
		t.Fatalf("seed hooks path as directory: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		BinaryPath: filepath.Join(dir, "tools", "ca"),
		Profile:    ProfileWorkflow,
		Targets:    []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("expected Codex workflow install to report hooks.json write error")
	}
	if !strings.Contains(err.Error(), "hooks.json") {
		t.Errorf("Codex asset write error should identify hooks.json, got: %v", err)
	}
}

func TestSetup_HarnessCodex_ConfigIsNativeOnly(t *testing.T) {
	dir := newHarnessRepo(t)

	if _, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessCodex}}); err != nil {
		t.Fatalf("--harness codex InitRepo: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("read installed .codex/config.toml: %v", err)
	}
	content := string(data)
	for _, want := range []string{
		"[features]",
		"hooks = true",
		"[agents]",
		"enabled = true",
		"max_concurrent_threads_per_session = 8",
		"interrupt_message = true",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("installed codex config.toml missing native setting %q", want)
		}
	}
	for _, legacy := range []string{
		"[compound-agent]",
		"ca search",
		"ca phase-check",
		"ca verify-gates",
		"Phase Gate",
		"Verification Contract",
		"EPIC_COMPLETE",
		"git commit",
	} {
		if strings.Contains(content, legacy) {
			t.Errorf("installed codex config.toml retains legacy soft protocol %q", legacy)
		}
	}
}

func TestSetup_HarnessCodexMinimal_OmitsWorkflowTemplates(t *testing.T) {
	dir := newHarnessRepo(t)

	if _, err := InitRepo(dir, InitOptions{
		BinaryPath: filepath.Join(dir, "tools", "ca"),
		Profile:    ProfileMinimal,
		Targets:    []HarnessTarget{HarnessCodex},
	}); err != nil {
		t.Fatalf("--harness codex minimal InitRepo: %v", err)
	}

	for _, rel := range []string{
		filepath.Join(".codex", "agents"),
		filepath.Join(".agents", "skills"),
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
			t.Errorf("minimal Codex install must not create workflow template path %s", rel)
		}
	}
	for _, rel := range []string{
		"AGENTS.md",
		filepath.Join(".codex", "config.toml"),
		filepath.Join(".codex", "hooks.json"),
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("minimal Codex install should retain base asset %s: %v", rel, err)
		}
	}
}

func TestSetup_HarnessCodex_DowngradeToMinimalRequiresConfirmationAndPrunes(t *testing.T) {
	dir := newHarnessRepo(t)
	binaryPath := filepath.Join(dir, "bin", "ca")
	workflow := InitOptions{
		BinaryPath: binaryPath,
		Profile:    ProfileWorkflow,
		Targets:    []HarnessTarget{HarnessCodex},
	}
	if _, err := InitRepo(dir, workflow); err != nil {
		t.Fatalf("install workflow profile: %v", err)
	}

	minimal := InitOptions{
		BinaryPath: binaryPath,
		Profile:    ProfileMinimal,
		Targets:    []HarnessTarget{HarnessCodex},
	}
	if _, err := InitRepo(dir, minimal); err == nil {
		t.Fatal("workflow to minimal downgrade must require confirmation")
	}
	minimal.ConfirmPrune = true
	result, err := InitRepo(dir, minimal)
	if err != nil {
		t.Fatalf("confirmed workflow to minimal downgrade: %v", err)
	}
	if result.TemplatesPruned != 12 {
		t.Fatalf("TemplatesPruned = %d, want 12", result.TemplatesPruned)
	}
	for rel := range codexWorkflowFiles() {
		if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
			t.Errorf("workflow asset remains after minimal downgrade: %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".codex", "config.toml")); err != nil {
		t.Errorf("minimal config removed during downgrade: %v", err)
	}
}

func TestSetup_HarnessCodexSkipHooks_OmitsHooksOnly(t *testing.T) {
	dir := newHarnessRepo(t)

	if _, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileWorkflow,
		Targets:   []HarnessTarget{HarnessCodex},
	}); err != nil {
		t.Fatalf("--harness codex --skip-hooks InitRepo: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".codex", "hooks.json")); !os.IsNotExist(err) {
		t.Error("Codex install with SkipHooks must not create .codex/hooks.json")
	}
	for _, rel := range []string{
		"AGENTS.md",
		filepath.Join(".codex", "config.toml"),
		filepath.Join(".codex", "agents", "implementer.toml"),
		filepath.Join(".agents", "skills", "compound-work", "SKILL.md"),
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("SkipHooks should retain Codex template asset %s: %v", rel, err)
		}
	}
}

func TestSetup_HarnessCodexSkipTemplates_InstallsHooksOnly(t *testing.T) {
	dir := newHarnessRepo(t)
	binaryPath := filepath.Join(dir, "tools", "ca")

	if _, err := InitRepo(dir, InitOptions{
		SkipTemplates: true,
		BinaryPath:    binaryPath,
		Profile:       ProfileWorkflow,
		Targets:       []HarnessTarget{HarnessCodex},
	}); err != nil {
		t.Fatalf("--harness codex --skip-templates InitRepo: %v", err)
	}

	for _, rel := range []string{
		"AGENTS.md",
		filepath.Join(".codex", "config.toml"),
		filepath.Join(".codex", "agents"),
		filepath.Join(".agents", "skills"),
	} {
		if _, err := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(err) {
			t.Errorf("SkipTemplates must not create Codex template path %s", rel)
		}
	}
	hooks, err := os.ReadFile(filepath.Join(dir, ".codex", "hooks.json"))
	if err != nil {
		t.Fatalf("SkipTemplates should still install Codex hooks: %v", err)
	}
	if !strings.Contains(string(hooks), binaryPath) {
		t.Errorf("Codex hooks installed with SkipTemplates do not use BinaryPath %q", binaryPath)
	}
}

func TestSetup_HarnessMultiple_CommaSeparated(t *testing.T) {
	dir := newHarnessRepo(t)

	targets, _, err := ParseHarnessTargets([]string{"claude,agy"})
	if err != nil {
		t.Fatalf("parse targets: %v", err)
	}
	if _, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: targets}); err != nil {
		t.Fatalf("--harness claude,agy InitRepo: %v", err)
	}

	// Both claude and agy installed (agy appends its protocol to AGENTS.md).
	if _, err := os.Stat(filepath.Join(dir, ".claude", "agents", "compound")); err != nil {
		t.Errorf("expected .claude templates: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Errorf("expected AGENTS.md: %v", err)
	}
	// goose and codex NOT installed.
	if _, err := os.Stat(filepath.Join(dir, ".codex", "config.toml")); err == nil {
		t.Error("codex should not be installed")
	}
	if _, err := os.Stat(filepath.Join(dir, ".goosehints")); err == nil {
		t.Error("goose should not be installed")
	}
}

func TestSetup_HarnessGoose_Idempotent(t *testing.T) {
	dir := newHarnessRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	opts := InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessGoose}}
	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("first goose InitRepo: %v", err)
	}
	hooksPath := filepath.Join(home, ".agents", "plugins", "compound", "hooks", "hooks.json")
	first, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("read hooks.json: %v", err)
	}

	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("second goose InitRepo: %v", err)
	}
	second, err := os.ReadFile(hooksPath)
	if err != nil {
		t.Fatalf("read hooks.json (2nd): %v", err)
	}
	if string(first) != string(second) {
		t.Error("goose install is not idempotent: hooks.json changed on second run")
	}
}

func TestSetup_HarnessUnknown_RejectedBeforeWrites(t *testing.T) {
	_, _, err := ParseHarnessTargets([]string{"frobnicate"})
	if err == nil {
		t.Fatal("unknown harness target should be rejected")
	}
}

// agy is the functional loop engine: it writes its protocol into AGENTS.md (its
// native memory file) and nothing else. The AGENTS.md must carry the full soft
// phase-gate protocol. No codex, goose, or .claude assets are written for an
// agy-only target.
func TestSetup_HarnessAgy_InstallsAgentsOnly(t *testing.T) {
	dir := newHarnessRepo(t)

	if _, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessAgy}}); err != nil {
		t.Fatalf("--harness agy InitRepo: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatalf("expected AGENTS.md for agy target: %v", err)
	}
	got := string(data)
	for _, want := range []string{
		"ca search", "ca phase-check", "ca verify-gates",
		"Phase Gate", "Verification Contract",
		"EPIC_COMPLETE", "EPIC_FAILED", "HUMAN_REQUIRED",
		"git add -A", "git commit", "git push",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("installed agy AGENTS.md missing protocol element %q", want)
		}
	}

	// No other harness assets for an agy-only target.
	for _, p := range []string{
		filepath.Join(dir, ".codex", "config.toml"),
		filepath.Join(dir, ".goosehints"),
		filepath.Join(dir, "GEMINI.md"),
		filepath.Join(dir, ".claude", "agents", "compound"),
	} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("agy-only target should not create %s", p)
		}
	}
}

func TestSetup_HarnessAgy_Idempotent(t *testing.T) {
	dir := newHarnessRepo(t)

	opts := InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessAgy}}
	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("first agy InitRepo: %v", err)
	}
	agentsPath := filepath.Join(dir, "AGENTS.md")
	first, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("second agy InitRepo: %v", err)
	}
	second, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatalf("read AGENTS.md (2nd): %v", err)
	}
	if string(first) != string(second) {
		t.Error("agy install is not idempotent: AGENTS.md changed on second run")
	}
}

// TestSetup_HarnessAgy_UpgradesStaleAntigravityBlock verifies the upgrade path: a
// repo carrying the old antigravity groundwork section in AGENTS.md is migrated.
// ca setup --harness agy must replace the managed marker block with the current
// agy protocol instead of skipping on the header match and leaving stale text.
func TestSetup_HarnessAgy_UpgradesStaleAntigravityBlock(t *testing.T) {
	dir := newHarnessRepo(t)
	stale := templates.AntigravityStartMarker + "\n" +
		"## Compound Agent Protocol (Antigravity)\n\n" +
		"> antigravity is groundwork only and is not yet a functional loop engine.\n" +
		templates.AntigravityEndMarker + "\n"
	agentsPath := filepath.Join(dir, "AGENTS.md")
	if err := os.WriteFile(agentsPath, []byte(stale), 0644); err != nil {
		t.Fatalf("seed stale AGENTS.md: %v", err)
	}

	opts := InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessAgy}}
	if _, err := InitRepo(dir, opts); err != nil {
		t.Fatalf("agy InitRepo over stale block: %v", err)
	}
	got, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	s := string(got)
	if strings.Contains(s, "groundwork only") {
		t.Error("stale antigravity groundwork text must be replaced on agy upgrade")
	}
	if !strings.Contains(s, "functional loop engine") {
		t.Error("agy upgrade must install the current agy protocol section")
	}
	if n := strings.Count(s, templates.AntigravityStartMarker); n != 1 {
		t.Errorf("expected exactly one managed block after upgrade, got %d", n)
	}
}

// Co-install collision guard: codex (which appends the lesson section to
// AGENTS.md) and agy (which appends its protocol section to AGENTS.md) must
// coexist in one AGENTS.md, plus a separate codex config.toml, with no install
// error and no section clobbering the other.
func TestSetup_HarnessCodexAgy_NoConflict(t *testing.T) {
	dir := newHarnessRepo(t)

	targets := []HarnessTarget{HarnessCodex, HarnessAgy}
	if _, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: targets}); err != nil {
		t.Fatalf("--harness codex,agy InitRepo: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	got := string(data)
	// Lesson section (from codex's UpdateAgentsMd) AND agy protocol.
	if !strings.Contains(got, "## Compound Agent Integration") {
		t.Error("co-install AGENTS.md missing the codex lesson section header")
	}
	if !strings.Contains(got, "## Compound Agent Protocol (Antigravity)") {
		t.Error("co-install AGENTS.md missing the agy protocol section header")
	}
	if !strings.Contains(got, "EPIC_COMPLETE") {
		t.Error("co-install AGENTS.md missing agy epic-completion marker")
	}
	// Codex config still written.
	if _, err := os.Stat(filepath.Join(dir, ".codex", "config.toml")); err != nil {
		t.Errorf("co-install expected .codex/config.toml: %v", err)
	}
}

// TestSetup_HarnessAliases_InstallAsAgy verifies the deprecated gemini and
// antigravity aliases still drive a full agy install (AGENTS.md protocol append)
// when threaded through ParseHarnessTargets.
func TestSetup_HarnessAliases_InstallAsAgy(t *testing.T) {
	for _, alias := range []string{"gemini", "antigravity"} {
		dir := newHarnessRepo(t)
		targets, warnings, err := ParseHarnessTargets([]string{alias})
		if err != nil {
			t.Fatalf("%s parse: %v", alias, err)
		}
		if len(warnings) == 0 {
			t.Errorf("%s alias should warn", alias)
		}
		if _, err := InitRepo(dir, InitOptions{SkipHooks: true, Targets: targets}); err != nil {
			t.Fatalf("--harness %s InitRepo: %v", alias, err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
		if err != nil {
			t.Fatalf("%s alias expected AGENTS.md: %v", alias, err)
		}
		if !strings.Contains(string(data), "## Compound Agent Protocol (Antigravity)") {
			t.Errorf("%s alias AGENTS.md missing agy protocol section", alias)
		}
	}
}

// compareDirTrees walks two directory trees and returns a non-empty diff
// description if they differ in structure or file content.
func compareDirTrees(t *testing.T, a, b string) string {
	t.Helper()
	af := readTree(t, a)
	bf := readTree(t, b)
	var diffs []string
	for rel, ac := range af {
		bc, ok := bf[rel]
		if !ok {
			diffs = append(diffs, "only in A: "+rel)
			continue
		}
		if ac != bc {
			diffs = append(diffs, "content differs: "+rel)
		}
	}
	for rel := range bf {
		if _, ok := af[rel]; !ok {
			diffs = append(diffs, "only in B: "+rel)
		}
	}
	return strings.Join(diffs, "\n")
}

// readTree returns a map of relative-path -> content for all files under root.
func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := make(map[string]string)
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		data, rErr := os.ReadFile(p)
		if rErr == nil {
			out[rel] = string(data)
		}
		return nil
	})
	return out
}
