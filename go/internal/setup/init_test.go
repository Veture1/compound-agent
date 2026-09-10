package setup

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitRepo_CreatesDirectories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// Create a .git dir to simulate a repo
	os.MkdirAll(filepath.Join(dir, ".git"), 0755)

	result, err := InitRepo(dir, InitOptions{
		SkipHooks:     true,
		SkipTemplates: true,
	})
	if err != nil {
		t.Fatalf("InitRepo failed: %v", err)
	}

	// Check lessons directory exists
	lessonsDir := filepath.Join(dir, ".compound-agent", "lessons")
	if _, err := os.Stat(lessonsDir); os.IsNotExist(err) {
		t.Error("expected .compound-agent/lessons/ directory to be created")
	}

	// Check index.jsonl exists
	indexFile := filepath.Join(lessonsDir, "index.jsonl")
	if _, err := os.Stat(indexFile); os.IsNotExist(err) {
		t.Error("expected index.jsonl to be created")
	}

	// Check cache directory exists
	cacheDir := filepath.Join(dir, ".compound-agent", ".cache")
	if _, err := os.Stat(cacheDir); os.IsNotExist(err) {
		t.Error("expected .compound-agent/.cache/ directory to be created")
	}

	if !result.Success {
		t.Error("expected success=true")
	}
}

func TestInitRepo_Idempotent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".git"), 0755)

	opts := InitOptions{SkipHooks: true, SkipTemplates: true}
	_, err := InitRepo(dir, opts)
	if err != nil {
		t.Fatalf("first InitRepo failed: %v", err)
	}

	// Write something to index.jsonl
	indexFile := filepath.Join(dir, ".compound-agent", "lessons", "index.jsonl")
	os.WriteFile(indexFile, []byte(`{"id":"test"}`+"\n"), 0644)

	// Second run should not overwrite existing files
	_, err = InitRepo(dir, opts)
	if err != nil {
		t.Fatalf("second InitRepo failed: %v", err)
	}

	data, _ := os.ReadFile(indexFile)
	if string(data) != `{"id":"test"}`+"\n" {
		t.Error("expected existing index.jsonl to be preserved")
	}
}

func TestInitRepo_InstallsHooks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".git"), 0755)

	result, err := InitRepo(dir, InitOptions{})
	if err != nil {
		t.Fatalf("InitRepo failed: %v", err)
	}

	// Check that settings.json was created with hooks
	settingsPath := filepath.Join(dir, ".claude", "settings.json")
	settings, err := ReadClaudeSettings(settingsPath)
	if err != nil {
		t.Fatalf("failed to read settings: %v", err)
	}

	if !HasAllHooks(settings) {
		t.Error("expected all hooks to be installed")
	}

	if !result.HooksInstalled {
		t.Error("expected HooksInstalled=true")
	}
}

func TestInitRepo_InstallsTemplates(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".git"), 0755)

	result, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
	})
	if err != nil {
		t.Fatalf("InitRepo failed: %v", err)
	}

	if result.AgentsInstalled == 0 {
		t.Error("expected agent templates to be installed")
	}
	if result.CommandsInstalled == 0 {
		t.Error("expected command templates to be installed")
	}
	if result.SkillsInstalled == 0 {
		t.Error("expected phase skills to be installed")
	}
	if result.RoleSkillsInstalled == 0 {
		t.Error("expected agent role skills to be installed")
	}
	if result.DocsInstalled == 0 {
		t.Error("expected doc templates to be installed")
	}
	if result.ResearchInstalled == 0 {
		t.Error("expected research docs to be installed")
	}
	if !result.AgentsMdUpdated {
		t.Error("expected AGENTS.md to be updated")
	}
	if !result.ClaudeMdUpdated {
		t.Error("expected CLAUDE.md to be updated")
	}

	// Verify a sample file exists
	repoAnalyst := filepath.Join(dir, ".claude", "agents", "compound", "repo-analyst.md")
	if _, err := os.Stat(repoAnalyst); os.IsNotExist(err) {
		t.Error("missing repo-analyst.md agent template")
	}

	// Verify idempotency on second run
	result2, err := InitRepo(dir, InitOptions{SkipHooks: true})
	if err != nil {
		t.Fatalf("second InitRepo failed: %v", err)
	}
	totalTemplates := result2.AgentsInstalled + result2.CommandsInstalled +
		result2.SkillsInstalled + result2.RoleSkillsInstalled + result2.DocsInstalled +
		result2.ResearchInstalled
	if totalTemplates != 0 {
		t.Errorf("idempotent init installed %d templates, want 0", totalTemplates)
	}
	totalUpdated := result2.AgentsUpdated + result2.CommandsUpdated +
		result2.SkillsUpdated + result2.RoleSkillsUpdated + result2.DocsUpdated +
		result2.ResearchUpdated
	if totalUpdated != 0 {
		t.Errorf("idempotent init updated %d templates, want 0", totalUpdated)
	}
	if result2.AgentsMdUpdated {
		t.Error("expected AGENTS.md not to be updated on second call")
	}
}

func TestEnsureGitignore(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if err := EnsureGitignore(dir); err != nil {
		t.Fatalf("EnsureGitignore failed: %v", err)
	}

	gitignorePath := filepath.Join(dir, ".claude", ".gitignore")
	data, err := os.ReadFile(gitignorePath)
	if err != nil {
		t.Fatalf("failed to read .gitignore: %v", err)
	}

	content := string(data)
	if content == "" {
		t.Error("expected non-empty .gitignore")
	}

	// Verify all patterns are present
	for _, pattern := range []string{
		"# compound-agent managed",
		".cache/",
		"*.sqlite",
		"*.sqlite-shm",
		"*.sqlite-wal",
		".ca-hints-shown",
		"skills/compound/skills_index.json",
	} {
		if !strings.Contains(content, pattern) {
			t.Errorf("missing pattern %q in .gitignore", pattern)
		}
	}
}

func TestEnsureGitignore_Idempotent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// First call creates the file
	if err := EnsureGitignore(dir); err != nil {
		t.Fatalf("first call: %v", err)
	}

	gitignorePath := filepath.Join(dir, ".claude", ".gitignore")
	first, _ := os.ReadFile(gitignorePath)

	// Second call should be a no-op
	if err := EnsureGitignore(dir); err != nil {
		t.Fatalf("second call: %v", err)
	}

	second, _ := os.ReadFile(gitignorePath)
	if string(first) != string(second) {
		t.Error("expected idempotent gitignore, content changed on second call")
	}
}

func TestEnsureGitignore_AppendsToExisting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitignoreDir := filepath.Join(dir, ".claude")
	os.MkdirAll(gitignoreDir, 0755)

	// Pre-existing gitignore with unrelated content
	gitignorePath := filepath.Join(gitignoreDir, ".gitignore")
	os.WriteFile(gitignorePath, []byte("node_modules/\n"), 0644)

	if err := EnsureGitignore(dir); err != nil {
		t.Fatalf("EnsureGitignore failed: %v", err)
	}

	data, _ := os.ReadFile(gitignorePath)
	content := string(data)
	if !strings.Contains(content, "node_modules/") {
		t.Error("existing content was lost")
	}
	if !strings.Contains(content, "# compound-agent managed") {
		t.Error("marker not appended")
	}
	if !strings.Contains(content, ".ca-hints-shown") {
		t.Error("patterns not appended")
	}
}

func TestInitRepo_UpgradesStaleHooks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	// First install with npx fallback (no binary path)
	_, err := InitRepo(dir, InitOptions{
		SkipTemplates: true,
		BinaryPath:    "", // npx fallback
	})
	if err != nil {
		t.Fatalf("first InitRepo failed: %v", err)
	}

	// Verify hooks use npx
	settingsPath := filepath.Join(dir, ".claude", "settings.json")
	settings, err := ReadClaudeSettings(settingsPath)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	hooks := settings["hooks"].(map[string]any)
	sessionStart := hooks["SessionStart"].([]any)
	entry := sessionStart[0].(map[string]any)
	hooksList := entry["hooks"].([]any)
	cmd := hooksList[0].(map[string]any)["command"].(string)
	if !strings.Contains(cmd, "npx ca") {
		t.Fatalf("expected npx hooks after first install, got: %s", cmd)
	}

	// Second init with binary path → should upgrade stale hooks
	result, err := InitRepo(dir, InitOptions{
		SkipTemplates: true,
		BinaryPath:    "/usr/local/bin/ca",
	})
	if err != nil {
		t.Fatalf("second InitRepo failed: %v", err)
	}
	if !result.HooksUpgraded {
		t.Error("expected HooksUpgraded=true")
	}

	// Verify hooks now use binary path
	settings, err = ReadClaudeSettings(settingsPath)
	if err != nil {
		t.Fatalf("read settings after upgrade: %v", err)
	}
	hooks = settings["hooks"].(map[string]any)
	sessionStart = hooks["SessionStart"].([]any)
	entry = sessionStart[0].(map[string]any)
	hooksList = entry["hooks"].([]any)
	cmd = hooksList[0].(map[string]any)["command"].(string)
	if strings.Contains(cmd, "npx") {
		t.Errorf("hooks still use npx after upgrade: %s", cmd)
	}
	if !strings.Contains(cmd, "/usr/local/bin/ca") {
		t.Errorf("hooks should use binary path, got: %s", cmd)
	}
}

func TestInitRepo_UpdatesStalePlugin(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	// First install
	_, err := InitRepo(dir, InitOptions{SkipHooks: true})
	if err != nil {
		t.Fatalf("first InitRepo failed: %v", err)
	}

	// Manually write stale plugin.json
	pluginPath := filepath.Join(dir, ".claude", "plugin.json")
	if err := os.WriteFile(pluginPath, []byte(`{"name":"compound-agent","version":"1.8.0"}`), 0644); err != nil {
		t.Fatalf("write stale plugin.json: %v", err)
	}

	// Second init should update plugin version
	result, err := InitRepo(dir, InitOptions{SkipHooks: true})
	if err != nil {
		t.Fatalf("second InitRepo failed: %v", err)
	}
	if !result.PluginUpdated {
		t.Error("expected PluginUpdated=true")
	}
}

func TestInitRepo_DedupesDuplicateHooks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipTemplates: true,
		BinaryPath:    "/usr/local/bin/ca",
	})
	if err != nil {
		t.Fatalf("first InitRepo failed: %v", err)
	}

	settingsPath := filepath.Join(dir, ".claude", "settings.json")
	settings, err := ReadClaudeSettings(settingsPath)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	hooks := settings["hooks"].(map[string]any)
	hooks["SessionStart"] = append(hooks["SessionStart"].([]any), hookEntry("", "/usr/local/bin/ca prime 2>/dev/null || true"))
	if err := WriteClaudeSettings(settingsPath, settings); err != nil {
		t.Fatalf("write duplicated settings: %v", err)
	}

	if !HooksNeedDedupe(settings) {
		t.Fatal("expected duplicate hooks before second init")
	}

	_, err = InitRepo(dir, InitOptions{
		SkipTemplates: true,
		BinaryPath:    "/usr/local/bin/ca",
	})
	if err != nil {
		t.Fatalf("second InitRepo failed: %v", err)
	}

	settings, err = ReadClaudeSettings(settingsPath)
	if err != nil {
		t.Fatalf("read reconciled settings: %v", err)
	}
	if HooksNeedDedupe(settings) {
		t.Error("expected duplicate hooks to be removed")
	}
	if got := len(settings["hooks"].(map[string]any)["SessionStart"].([]any)); got != 1 {
		t.Errorf("expected 1 SessionStart entry after init reconciliation, got %d", got)
	}
}

func TestInitRepo_UpdatesStaleTemplates(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	// First install
	result, err := InitRepo(dir, InitOptions{SkipHooks: true})
	if err != nil {
		t.Fatalf("first InitRepo: %v", err)
	}
	if result.AgentsInstalled == 0 {
		t.Fatal("expected agent templates installed")
	}

	// Modify an agent template to simulate staleness
	agentsDir := filepath.Join(dir, ".claude", "agents", "compound")
	entries, err := os.ReadDir(agentsDir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	stalePath := filepath.Join(agentsDir, entries[0].Name())
	if err := os.WriteFile(stalePath, []byte("# stale\n"), 0644); err != nil {
		t.Fatalf("write stale: %v", err)
	}

	// Re-init should detect and update stale templates
	result2, err := InitRepo(dir, InitOptions{SkipHooks: true})
	if err != nil {
		t.Fatalf("second InitRepo: %v", err)
	}
	if result2.AgentsUpdated == 0 {
		t.Error("expected AgentsUpdated > 0")
	}

	// Verify content was restored
	content, err := os.ReadFile(stalePath)
	if err != nil {
		t.Fatalf("read restored: %v", err)
	}
	if string(content) == "# stale\n" {
		t.Error("stale content not overwritten")
	}
}

func TestInitRepo_PrunesStaleTemplates(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	// First install
	_, err := InitRepo(dir, InitOptions{SkipHooks: true})
	if err != nil {
		t.Fatalf("first InitRepo: %v", err)
	}

	// Add retired files to managed directories
	agentsDir := filepath.Join(dir, ".claude", "agents", "compound")
	if err := os.WriteFile(filepath.Join(agentsDir, "retired-agent.md"), []byte("# old\n"), 0644); err != nil {
		t.Fatalf("write retired: %v", err)
	}
	staleRole := filepath.Join(dir, ".claude", "skills", "compound", "agents", "retired-role")
	if err := os.MkdirAll(staleRole, 0755); err != nil {
		t.Fatalf("mkdir retired-role: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staleRole, "SKILL.md"), []byte("# old\n"), 0644); err != nil {
		t.Fatalf("write retired SKILL.md: %v", err)
	}

	// Re-init should prune stale files
	result, err := InitRepo(dir, InitOptions{SkipHooks: true})
	if err != nil {
		t.Fatalf("second InitRepo: %v", err)
	}
	if result.TemplatesPruned == 0 {
		t.Error("expected TemplatesPruned > 0")
	}

	// Verify retired files are gone
	if _, err := os.Stat(filepath.Join(agentsDir, "retired-agent.md")); !os.IsNotExist(err) {
		t.Error("retired-agent.md should be removed")
	}
	if _, err := os.Stat(staleRole); !os.IsNotExist(err) {
		t.Error("retired-role directory should be removed")
	}
}

func TestInitRepo_CreatesArtifactRoot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".git"), 0755)

	_, err := InitRepo(dir, InitOptions{SkipHooks: true, SkipTemplates: true})
	if err != nil {
		t.Fatalf("InitRepo failed: %v", err)
	}

	artifactDir := filepath.Join(dir, ArtifactRoot)
	if _, err := os.Stat(artifactDir); os.IsNotExist(err) {
		t.Error("expected .compound-agent/ directory to be created")
	}
}

func TestEnsureRootGitignore(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if err := EnsureRootGitignore(dir); err != nil {
		t.Fatalf("EnsureRootGitignore failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("failed to read root .gitignore: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, "# compound-agent managed") {
		t.Error("missing marker in root .gitignore")
	}
	if !strings.Contains(content, ArtifactRoot+"/") {
		t.Errorf("missing %s/ in root .gitignore", ArtifactRoot)
	}
}

func TestEnsureRootGitignore_RejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	externalPath := filepath.Join(t.TempDir(), "outside.gitignore")
	want := []byte("keep\n")
	if err := os.WriteFile(externalPath, want, 0o644); err != nil {
		t.Fatalf("seed external gitignore: %v", err)
	}
	if err := os.Symlink(externalPath, filepath.Join(dir, ".gitignore")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	if err := EnsureRootGitignore(dir); err == nil {
		t.Fatal("EnsureRootGitignore must reject a symlink")
	}
	if got, err := os.ReadFile(externalPath); err != nil || string(got) != string(want) {
		t.Errorf("external gitignore changed: data=%q err=%v", got, err)
	}
}

func TestEnsureRootGitignore_TracksLessonsButIgnoresCacheAndRuntime(t *testing.T) {
	dir := t.TempDir()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required to verify ignore behavior")
	}
	if output, err := exec.Command("git", "-C", dir, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}

	paths := map[string]string{
		"index":         ".compound-agent/lessons/index.jsonl",
		"patterns":      ".compound-agent/lessons/cct-patterns.jsonl",
		"lessonScratch": ".compound-agent/lessons/scratch.tmp",
		"cache":         ".compound-agent/.cache/lessons.sqlite",
		"runtimeLog":    ".compound-agent/agent_logs/run.log",
		"runtimeState":  ".compound-agent/.ca-phase-state.json",
	}
	for _, rel := range paths {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte("test\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	if err := EnsureRootGitignore(dir); err != nil {
		t.Fatalf("EnsureRootGitignore: %v", err)
	}
	for _, name := range []string{"index", "patterns"} {
		if gitPathIgnored(t, dir, paths[name]) {
			t.Errorf("canonical lessons JSONL %s must remain visible to git", paths[name])
		}
	}
	if !gitPathIgnored(t, dir, paths["cache"]) {
		t.Error("neutral SQLite cache must be ignored")
	}
	for _, name := range []string{"lessonScratch", "runtimeLog", "runtimeState"} {
		if !gitPathIgnored(t, dir, paths[name]) {
			t.Errorf("neutral non-lesson artifact %s must be ignored", paths[name])
		}
	}
}

func gitPathIgnored(t *testing.T, repoRoot, rel string) bool {
	t.Helper()
	err := exec.Command("git", "-C", repoRoot, "check-ignore", "--quiet", "--no-index", "--", rel).Run()
	if err == nil {
		return true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false
	}
	t.Fatalf("git check-ignore %s: %v", rel, err)
	return false
}

func TestEnsureRootGitignore_Idempotent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	if err := EnsureRootGitignore(dir); err != nil {
		t.Fatalf("first call: %v", err)
	}
	first, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))

	if err := EnsureRootGitignore(dir); err != nil {
		t.Fatalf("second call: %v", err)
	}
	second, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))

	if string(first) != string(second) {
		t.Error("root .gitignore changed on second call")
	}
}

func TestEnsureRootGitignore_AppendsToExisting(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	existing := "node_modules/\ndist/\n"
	os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(existing), 0644)

	if err := EnsureRootGitignore(dir); err != nil {
		t.Fatalf("EnsureRootGitignore failed: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	content := string(data)
	if !strings.Contains(content, "node_modules/") {
		t.Error("existing content was lost")
	}
	if !strings.Contains(content, ArtifactRoot+"/") {
		t.Error("artifact root not appended")
	}
}

func TestEnsureRootGitignore_MigratesStaleEntries(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Simulate old-style marker block with individual entries
	stale := "# compound-agent managed\nagent_logs/\ninfinity-loop.sh\npolish-loop.sh\n"
	os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(stale), 0644)

	if err := EnsureRootGitignore(dir); err != nil {
		t.Fatalf("EnsureRootGitignore failed: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(dir, ".gitignore"))
	content := string(data)
	if !strings.Contains(content, ArtifactRoot+"/") {
		t.Error("new entry not present after migration")
	}
	if strings.Contains(content, "agent_logs/") {
		t.Error("stale agent_logs/ entry should be replaced")
	}
}

func TestInitRepo_CodexOnlyCreatesNeutralLessonsWithoutClaudeDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks:     true,
		SkipTemplates: true,
		Profile:       ProfileMinimal,
		Targets:       []HarnessTarget{HarnessCodex},
	})
	if err != nil {
		t.Fatalf("Codex-only InitRepo: %v", err)
	}

	neutralIndex := filepath.Join(dir, ".compound-agent", "lessons", "index.jsonl")
	if _, err := os.Stat(neutralIndex); err != nil {
		t.Errorf("Codex-only setup did not create neutral lessons store: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".claude")); !os.IsNotExist(err) {
		t.Errorf("Codex-only setup must not create .claude: %v", err)
	}
}

func TestInitRepo_CodexMigratesLegacyLessonsDirectoryByteForByte(t *testing.T) {
	dir := t.TempDir()
	legacyDir := filepath.Join(dir, ".claude", "lessons")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatalf("mkdir legacy lessons: %v", err)
	}
	wantFiles := map[string][]byte{
		"index.jsonl":        []byte("{\"id\":\"legacy\",\"insight\":\"keep bytes \\r\\n\"}\r\n"),
		"cct-patterns.jsonl": []byte("{\"pattern\":\"alpha\"}\n{\"pattern\":\"beta\"}"),
	}
	for name, data := range wantFiles {
		if err := os.WriteFile(filepath.Join(legacyDir, name), data, 0o644); err != nil {
			t.Fatalf("seed legacy %s: %v", name, err)
		}
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks:     true,
		SkipTemplates: true,
		Profile:       ProfileMinimal,
		Targets:       []HarnessTarget{HarnessCodex},
	})
	if err != nil {
		t.Fatalf("Codex InitRepo with legacy lessons: %v", err)
	}

	neutralDir := filepath.Join(dir, ".compound-agent", "lessons")
	for name, want := range wantFiles {
		got, err := os.ReadFile(filepath.Join(neutralDir, name))
		if err != nil {
			t.Fatalf("read migrated %s: %v", name, err)
		}
		if string(got) != string(want) {
			t.Errorf("migrated %s changed bytes: got %q, want %q", name, got, want)
		}
	}
	if _, err := os.Stat(legacyDir); !os.IsNotExist(err) {
		t.Errorf("legacy lessons directory remains after successful migration: %v", err)
	}
}

func TestInitRepo_CodexRefusesConflictingLessonsStoresBeforeInstallingAssets(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, ".claude", "lessons", "index.jsonl")
	neutralPath := filepath.Join(dir, ".compound-agent", "lessons", "index.jsonl")
	legacyData := []byte(`{"id":"Llegacy","type":"lesson","trigger":"t","insight":"legacy","tags":[],"source":"manual","context":{"tool":"test","intent":"conflict"},"created":"2026-01-01T00:00:00Z","confirmed":true,"supersedes":[],"related":[]}` + "\n")
	neutralData := []byte(`{"id":"Lneutral","type":"lesson","trigger":"t","insight":"neutral","tags":[],"source":"manual","context":{"tool":"test","intent":"conflict"},"created":"2026-01-01T00:00:00Z","confirmed":true,"supersedes":[],"related":[]}` + "\n")
	for path, data := range map[string][]byte{
		legacyPath:  legacyData,
		neutralPath: neutralData,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatalf("seed %s: %v", path, err)
		}
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileWorkflow,
		Targets:   []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("Codex setup must refuse ambiguous legacy and neutral lessons stores")
	}
	if !strings.Contains(err.Error(), "lessons") {
		t.Errorf("conflict error should identify lessons stores, got: %v", err)
	}

	for path, want := range map[string][]byte{
		legacyPath:  legacyData,
		neutralPath: neutralData,
	} {
		got, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Errorf("conflict did not preserve %s: %v", path, readErr)
		} else if string(got) != string(want) {
			t.Errorf("conflict changed %s: got %q, want %q", path, got, want)
		}
	}
	for _, rel := range []string{".codex", ".agents", "AGENTS.md"} {
		if _, statErr := os.Stat(filepath.Join(dir, rel)); !os.IsNotExist(statErr) {
			t.Errorf("setup created Codex asset %s before reporting lessons conflict: %v", rel, statErr)
		}
	}
}

func TestInitRepo_RejectsSymlinkedLegacyLessonsBeforeInstallingAssets(t *testing.T) {
	dir := t.TempDir()
	externalDir := t.TempDir()
	legacyDir := filepath.Join(dir, ".claude", "lessons")
	if err := os.MkdirAll(filepath.Dir(legacyDir), 0o755); err != nil {
		t.Fatalf("mkdir legacy parent: %v", err)
	}
	if err := os.Symlink(externalDir, legacyDir); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileWorkflow,
		Targets:   []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("setup must reject a symlinked legacy lessons directory")
	}
	if !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("error should identify symbolic link, got: %v", err)
	}
	for _, rel := range []string{".compound-agent", ".codex", ".agents", "AGENTS.md"} {
		if _, statErr := os.Lstat(filepath.Join(dir, rel)); !os.IsNotExist(statErr) {
			t.Errorf("setup created %s before rejecting symlink: %v", rel, statErr)
		}
	}
}

func TestInitRepo_RejectsSymlinkedLegacyLessonFileBeforeMigration(t *testing.T) {
	dir := t.TempDir()
	legacyDir := filepath.Join(dir, ".claude", "lessons")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatalf("mkdir legacy lessons: %v", err)
	}
	externalPath := filepath.Join(t.TempDir(), "outside.jsonl")
	want := []byte("outside\n")
	if err := os.WriteFile(externalPath, want, 0o644); err != nil {
		t.Fatalf("write external file: %v", err)
	}
	legacyIndex := filepath.Join(legacyDir, "index.jsonl")
	if err := os.Symlink(externalPath, legacyIndex); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileMinimal,
		Targets:   []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("setup must reject a symlinked legacy lesson file")
	}
	if _, err := os.Lstat(legacyIndex); err != nil {
		t.Errorf("legacy store moved before complete preflight: %v", err)
	}
	if got, err := os.ReadFile(externalPath); err != nil || string(got) != string(want) {
		t.Errorf("external file changed: data=%q err=%v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, ".compound-agent")); !os.IsNotExist(err) {
		t.Errorf("neutral root created before migration preflight failed: %v", err)
	}
}

func TestInitRepo_PreflightsStorageTypesBeforeLegacyMigration(t *testing.T) {
	tests := []struct {
		name string
		seed func(t *testing.T, repoRoot string)
	}{
		{
			name: "legacy lessons root is a file",
			seed: func(t *testing.T, repoRoot string) {
				t.Helper()
				path := filepath.Join(repoRoot, ".claude", "lessons")
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("legacy bytes\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "neutral cache is a file",
			seed: func(t *testing.T, repoRoot string) {
				t.Helper()
				path := filepath.Join(repoRoot, ".compound-agent", ".cache")
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("not a directory\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "root gitignore is a directory",
			seed: func(t *testing.T, repoRoot string) {
				t.Helper()
				if err := os.Mkdir(filepath.Join(repoRoot, ".gitignore"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			legacyDir := filepath.Join(dir, ".claude", "lessons")
			if tt.name != "legacy lessons root is a file" {
				if err := os.MkdirAll(legacyDir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(legacyDir, "index.jsonl"), []byte("legacy\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			tt.seed(t, dir)

			_, err := InitRepo(dir, InitOptions{
				SkipHooks: true,
				Profile:   ProfileMinimal,
				Targets:   []HarnessTarget{HarnessCodex},
			})
			if err == nil {
				t.Fatal("setup must fail storage type preflight")
			}
			if _, statErr := os.Lstat(legacyDir); statErr != nil {
				t.Errorf("legacy lessons moved before preflight failure: %v", statErr)
			}
		})
	}
}

func TestInitRepo_RejectsLegacyIndexDirectoryBeforeMigration(t *testing.T) {
	dir := t.TempDir()
	legacyIndex := filepath.Join(dir, ".claude", "lessons", "index.jsonl")
	if err := os.MkdirAll(legacyIndex, 0o755); err != nil {
		t.Fatalf("seed legacy index directory: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileMinimal,
		Targets:   []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("setup must reject a lessons index directory")
	}
	if _, statErr := os.Lstat(legacyIndex); statErr != nil {
		t.Errorf("legacy index moved before path type validation: %v", statErr)
	}
	if _, statErr := os.Lstat(filepath.Join(dir, ".compound-agent")); !os.IsNotExist(statErr) {
		t.Errorf("neutral storage created before path type validation: %v", statErr)
	}
}

func TestInitRepo_RejectsSymlinkedLegacyRuntimeBeforeLessonsMigration(t *testing.T) {
	dir := t.TempDir()
	legacyLessons := filepath.Join(dir, ".claude", "lessons")
	if err := os.MkdirAll(legacyLessons, 0o755); err != nil {
		t.Fatalf("mkdir legacy lessons: %v", err)
	}
	if err := os.WriteFile(filepath.Join(legacyLessons, "index.jsonl"), []byte("legacy\n"), 0o644); err != nil {
		t.Fatalf("seed legacy lessons: %v", err)
	}
	external := t.TempDir()
	if err := os.Symlink(external, filepath.Join(dir, "agent_logs")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := InitRepo(dir, InitOptions{
		SkipHooks: true,
		Profile:   ProfileMinimal,
		Targets:   []HarnessTarget{HarnessCodex},
	})
	if err == nil {
		t.Fatal("setup must reject a symlinked legacy runtime artifact")
	}
	if _, err := os.Stat(filepath.Join(legacyLessons, "index.jsonl")); err != nil {
		t.Errorf("lessons moved before runtime preflight failure: %v", err)
	}
}

func TestMigrateLegacyArtifacts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Create legacy artifacts
	os.MkdirAll(filepath.Join(dir, "agent_logs"), 0755)
	os.WriteFile(filepath.Join(dir, "agent_logs", "test.log"), []byte("log data"), 0644)
	os.WriteFile(filepath.Join(dir, "infinity-loop.sh"), []byte("#!/bin/bash"), 0755)
	os.WriteFile(filepath.Join(dir, "polish-loop.sh"), []byte("#!/bin/bash"), 0755)

	if err := MigrateLegacyArtifacts(dir); err != nil {
		t.Fatalf("MigrateLegacyArtifacts failed: %v", err)
	}

	// Verify moved
	artifactRoot := filepath.Join(dir, ArtifactRoot)
	if _, err := os.Stat(filepath.Join(artifactRoot, ArtifactLogDir, "test.log")); os.IsNotExist(err) {
		t.Error("agent_logs/test.log not migrated")
	}
	if _, err := os.Stat(filepath.Join(artifactRoot, "infinity-loop.sh")); os.IsNotExist(err) {
		t.Error("infinity-loop.sh not migrated")
	}
	if _, err := os.Stat(filepath.Join(artifactRoot, "polish-loop.sh")); os.IsNotExist(err) {
		t.Error("polish-loop.sh not migrated")
	}

	// Verify legacy removed
	if _, err := os.Stat(filepath.Join(dir, "agent_logs")); !os.IsNotExist(err) {
		t.Error("legacy agent_logs/ should be removed after migration")
	}
	if _, err := os.Stat(filepath.Join(dir, "infinity-loop.sh")); !os.IsNotExist(err) {
		t.Error("legacy infinity-loop.sh should be removed after migration")
	}
}

func TestMigrateLegacyArtifacts_ConflictGuard(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Create both legacy and new-location artifacts
	os.MkdirAll(filepath.Join(dir, "agent_logs"), 0755)
	os.WriteFile(filepath.Join(dir, "agent_logs", "old.log"), []byte("old"), 0644)

	artifactRoot := filepath.Join(dir, ArtifactRoot)
	os.MkdirAll(filepath.Join(artifactRoot, ArtifactLogDir), 0755)
	os.WriteFile(filepath.Join(artifactRoot, ArtifactLogDir, "new.log"), []byte("new"), 0644)

	if err := MigrateLegacyArtifacts(dir); err != nil {
		t.Fatalf("MigrateLegacyArtifacts failed: %v", err)
	}

	// Legacy should still exist (skipped)
	if _, err := os.Stat(filepath.Join(dir, "agent_logs", "old.log")); os.IsNotExist(err) {
		t.Error("legacy should be preserved on conflict")
	}
	// New should be untouched
	data, _ := os.ReadFile(filepath.Join(artifactRoot, ArtifactLogDir, "new.log"))
	if string(data) != "new" {
		t.Error("new-location data should be untouched")
	}
}

func TestMigrateLegacyArtifacts_NothingToMigrate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// No legacy artifacts — should be a no-op
	if err := MigrateLegacyArtifacts(dir); err != nil {
		t.Fatalf("MigrateLegacyArtifacts failed: %v", err)
	}

	// .compound-agent/ should exist (created by the function)
	if _, err := os.Stat(filepath.Join(dir, ArtifactRoot)); os.IsNotExist(err) {
		t.Error("artifact root should be created even with nothing to migrate")
	}
}

func TestMigrateLegacyArtifacts_StateFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Create legacy state files in .claude/
	claudeDir := filepath.Join(dir, ".claude")
	os.MkdirAll(claudeDir, 0755)
	os.WriteFile(filepath.Join(claudeDir, ".ca-phase-state.json"), []byte(`{"epic_id":"test"}`), 0644)
	os.WriteFile(filepath.Join(claudeDir, ".ca-failure-state.json"), []byte(`{"count":1}`), 0644)

	if err := MigrateLegacyArtifacts(dir); err != nil {
		t.Fatalf("MigrateLegacyArtifacts failed: %v", err)
	}

	artifactRoot := filepath.Join(dir, ArtifactRoot)

	// Verify moved
	data, err := os.ReadFile(filepath.Join(artifactRoot, ".ca-phase-state.json"))
	if err != nil {
		t.Error(".ca-phase-state.json not migrated")
	} else if string(data) != `{"epic_id":"test"}` {
		t.Errorf("phase state content = %q, want original", string(data))
	}

	if _, err := os.Stat(filepath.Join(artifactRoot, ".ca-failure-state.json")); os.IsNotExist(err) {
		t.Error(".ca-failure-state.json not migrated")
	}

	// Verify legacy removed
	if _, err := os.Stat(filepath.Join(claudeDir, ".ca-phase-state.json")); !os.IsNotExist(err) {
		t.Error("legacy .ca-phase-state.json should be removed after migration")
	}
}

func TestMigrateLegacyArtifacts_StateFileConflict(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Create legacy state file in .claude/
	claudeDir := filepath.Join(dir, ".claude")
	os.MkdirAll(claudeDir, 0755)
	os.WriteFile(filepath.Join(claudeDir, ".ca-phase-state.json"), []byte(`{"epic_id":"old"}`), 0644)

	// Create new-location state file in .compound-agent/
	artifactRoot := filepath.Join(dir, ArtifactRoot)
	os.MkdirAll(artifactRoot, 0755)
	os.WriteFile(filepath.Join(artifactRoot, ".ca-phase-state.json"), []byte(`{"epic_id":"new"}`), 0644)

	if err := MigrateLegacyArtifacts(dir); err != nil {
		t.Fatalf("MigrateLegacyArtifacts failed: %v", err)
	}

	// Legacy should still exist (skipped due to conflict)
	if _, err := os.Stat(filepath.Join(claudeDir, ".ca-phase-state.json")); os.IsNotExist(err) {
		t.Error("legacy should be preserved on conflict")
	}

	// New-location should be untouched
	data, _ := os.ReadFile(filepath.Join(artifactRoot, ".ca-phase-state.json"))
	if string(data) != `{"epic_id":"new"}` {
		t.Error("new-location data should be untouched on conflict")
	}
}

func TestInitRepo_DirsCreatedAccurate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".git"), 0755)

	opts := InitOptions{SkipHooks: true, SkipTemplates: true}

	// First run should create dirs
	result1, err := InitRepo(dir, opts)
	if err != nil {
		t.Fatalf("first InitRepo: %v", err)
	}
	if len(result1.DirsCreated) == 0 {
		t.Error("expected dirs created on first run")
	}

	// Second run should report 0 dirs created
	result2, err := InitRepo(dir, opts)
	if err != nil {
		t.Fatalf("second InitRepo: %v", err)
	}
	if len(result2.DirsCreated) != 0 {
		t.Errorf("expected 0 dirs created on re-run, got %d", len(result2.DirsCreated))
	}
}
