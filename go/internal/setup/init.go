package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nathandelacretaz/compound-agent/internal/build"
	"github.com/nathandelacretaz/compound-agent/internal/layout"
)

// ArtifactRoot is the directory name for all compound-agent runtime artifacts
// (loop scripts, agent logs). It lives at the repository root and is gitignored.
const ArtifactRoot = ".compound-agent"

// ArtifactLogDir is the subdirectory inside ArtifactRoot for agent logs.
const ArtifactLogDir = "agent_logs"

// InitOptions controls what init creates.
type InitOptions struct {
	SkipHooks     bool
	SkipTemplates bool   // Skip installing agent/command/skill/doc templates.
	BinaryPath    string // Path to the Go binary for hook commands. Codex requires an absolute path.

	// Profile selects which template and hook groups to install.
	// Empty string uses defaultProfile (ProfileFull) for backward compatibility.
	// See InitProfile for semantics.
	Profile InitProfile

	// ConfirmPrune acknowledges that running a lower profile than what's
	// currently installed will delete workflow templates from disk.
	// Without this flag, InitRepo errors rather than prune silently.
	ConfirmPrune bool

	// Targets selects which harness install targets to install. Empty means
	// the default Claude full install (byte-identical to before this flag).
	// When non-empty, ONLY the listed targets are installed.
	Targets []HarnessTarget
}

// InitResult reports what init did.
type InitResult struct {
	Success             bool
	HooksInstalled      bool
	HooksUpgraded       bool
	DirsCreated         []string
	FilesCreated        []string
	AgentsInstalled     int
	AgentsUpdated       int
	CommandsInstalled   int
	CommandsUpdated     int
	SkillsInstalled     int
	SkillsUpdated       int
	RoleSkillsInstalled int
	RoleSkillsUpdated   int
	DocsInstalled       int
	DocsUpdated         int
	ResearchInstalled   int
	ResearchUpdated     int
	TemplatesPruned     int
	AgentsMdUpdated     bool
	ClaudeMdUpdated     bool
	PluginCreated       bool
	PluginUpdated       bool

	// BundledSkillsInstalled counts newly created upstream SKILL.md files.
	BundledSkillsInstalled int

	// BundledSkillsPruned counts byte-identical bundled files removed on downgrade.
	BundledSkillsPruned int

	// Targets reports which harness install targets were installed.
	Targets []HarnessTarget

	// Warnings collects non-fatal advisories raised during install (e.g. a
	// harness was wired with an unresolved binary and falls back to npx).
	Warnings []string
}

// initClaudeDirectories creates only Claude-specific directories and ignore
// rules. Harness-neutral storage is initialized before any target installer.
func initClaudeDirectories(repoRoot string, result *InitResult) error {
	dirs := []string{
		filepath.Join(repoRoot, ".claude"),
		filepath.Join(repoRoot, ".claude", "agents", "compound"),
		filepath.Join(repoRoot, ".claude", "commands", "compound"),
		filepath.Join(repoRoot, ".claude", "skills", "compound"),
	}

	for _, dir := range dirs {
		_, statErr := os.Stat(dir)
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
		if os.IsNotExist(statErr) {
			result.DirsCreated = append(result.DirsCreated, dir)
		}
	}

	return EnsureGitignore(repoRoot)
}

// initNeutralStorage establishes the harness-neutral durable and cache layout.
// It runs after all option validation and before any harness-owned files are
// written. A legacy lessons directory is renamed as a unit so index and CCT
// files cannot be split across stores.
//
//nolint:cyclop,funlen // Storage setup keeps all conflict and migration failures explicit.
func initNeutralStorage(repoRoot string, result *InitResult) error {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return fmt.Errorf("resolve repository root %q: %w", repoRoot, err)
	}
	legacyDir := filepath.Join(absRoot, filepath.FromSlash(layout.LegacyLessonsDir))
	neutralDir := filepath.Join(absRoot, filepath.FromSlash(layout.CanonicalLessonsDir))
	cacheDir := filepath.Join(absRoot, filepath.FromSlash(layout.CanonicalCacheDir))
	gitignorePath := filepath.Join(absRoot, ".gitignore")
	for _, check := range []struct {
		path string
		dir  bool
	}{
		{filepath.Join(absRoot, layout.CanonicalRoot), true},
		{cacheDir, true},
		{gitignorePath, false},
	} {
		if err := validateOptionalPathType(absRoot, check.path, check.dir); err != nil {
			return err
		}
	}

	legacyExists, err := layout.SafePathExists(absRoot, legacyDir)
	if err != nil {
		return fmt.Errorf("inspect legacy lessons directory %s: %w", legacyDir, err)
	}
	neutralExists, err := layout.SafePathExists(absRoot, neutralDir)
	if err != nil {
		return fmt.Errorf("inspect canonical lessons directory %s: %w", neutralDir, err)
	}
	if legacyExists && neutralExists {
		return fmt.Errorf("conflicting lessons directories: both %s and %s exist", legacyDir, neutralDir)
	}
	if legacyExists {
		if err := validateLessonsTree(absRoot, legacyDir); err != nil {
			return fmt.Errorf("preflight legacy lessons directory %s: %w", legacyDir, err)
		}
		if err := validateLessonsDataFiles(absRoot, legacyDir); err != nil {
			return fmt.Errorf("preflight legacy lessons files: %w", err)
		}
	}
	if neutralExists {
		if err := validateLessonsTree(absRoot, neutralDir); err != nil {
			return fmt.Errorf("preflight canonical lessons directory %s: %w", neutralDir, err)
		}
		if err := validateLessonsDataFiles(absRoot, neutralDir); err != nil {
			return fmt.Errorf("preflight canonical lessons files: %w", err)
		}
	}
	if err := validateLegacyArtifacts(absRoot); err != nil {
		return fmt.Errorf("preflight legacy runtime artifacts: %w", err)
	}

	if legacyExists {
		if err := os.MkdirAll(filepath.Dir(neutralDir), 0755); err != nil {
			return fmt.Errorf("create neutral storage root: %w", err)
		}
		if err := os.Rename(legacyDir, neutralDir); err != nil {
			return fmt.Errorf("migrate lessons directory %s to %s: %w", legacyDir, neutralDir, err)
		}
		result.DirsCreated = append(result.DirsCreated, neutralDir)
	} else if !neutralExists {
		if err := os.MkdirAll(neutralDir, 0755); err != nil {
			return fmt.Errorf("create neutral lessons directory %s: %w", neutralDir, err)
		}
		result.DirsCreated = append(result.DirsCreated, neutralDir)
	}

	cacheExists, err := layout.SafePathExists(absRoot, cacheDir)
	if err != nil {
		return fmt.Errorf("inspect neutral cache directory %s: %w", cacheDir, err)
	}
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return fmt.Errorf("create neutral cache directory %s: %w", cacheDir, err)
	}
	if !cacheExists {
		result.DirsCreated = append(result.DirsCreated, cacheDir)
	}

	indexPath := filepath.Join(neutralDir, "index.jsonl")
	indexExists, err := layout.SafePathExists(absRoot, indexPath)
	if err != nil {
		return fmt.Errorf("inspect neutral lessons index %s: %w", indexPath, err)
	}
	if !indexExists {
		if err := os.WriteFile(indexPath, []byte{}, 0644); err != nil {
			return fmt.Errorf("create neutral lessons index %s: %w", indexPath, err)
		}
		result.FilesCreated = append(result.FilesCreated, indexPath)
	}

	if err := EnsureRootGitignore(absRoot); err != nil {
		return err
	}
	return MigrateLegacyArtifacts(absRoot)
}

func validateLessonsTree(repoRoot, lessonsDir string) error {
	info, err := os.Lstat(lessonsDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("lessons root is not a directory: %s", lessonsDir)
	}
	return filepath.WalkDir(lessonsDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic link is not allowed: %s", path)
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported lessons file type at %s", path)
		}
		_, err = layout.SafePathExists(repoRoot, path)
		return err
	})
}

func validateLessonsDataFiles(repoRoot, lessonsDir string) error {
	for _, name := range []string{"index.jsonl", "cct-patterns.jsonl"} {
		if err := validateOptionalPathType(repoRoot, filepath.Join(lessonsDir, name), false); err != nil {
			return err
		}
	}
	return nil
}

func validateOptionalPathType(repoRoot, path string, wantDir bool) error {
	exists, err := layout.SafePathExists(repoRoot, path)
	if err != nil {
		return fmt.Errorf("inspect managed path %s: %w", path, err)
	}
	if !exists {
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect managed path %s: %w", path, err)
	}
	if wantDir && !info.IsDir() {
		return fmt.Errorf("managed path must be a directory: %s", path)
	}
	if !wantDir && !info.Mode().IsRegular() {
		return fmt.Errorf("managed path must be a regular file: %s", path)
	}
	return nil
}

// initHooks installs or upgrades Claude Code hooks in settings.json.
// Only hooks whose minimum profile is <= the selected profile are installed.
// Hooks that don't belong to the selected profile are REMOVED so downgrading
// cleans up phase-guard etc.
func initHooks(repoRoot string, binaryPath string, profile InitProfile, result *InitResult) error {
	settingsPath := filepath.Join(repoRoot, ".claude", "settings.json")
	settings, err := ReadClaudeSettings(settingsPath)
	if err != nil {
		return fmt.Errorf("read settings: %w", err)
	}

	needsInstall := !HasAllHooksForProfile(settings, profile)
	needsUpgrade := HooksNeedUpgrade(settings, binaryPath)
	needsDedupe := HooksNeedDedupe(settings)
	hasOutOfProfile := hooksHaveOutOfProfileEntries(settings, profile)

	if needsInstall || needsUpgrade || needsDedupe || hasOutOfProfile {
		AddHooksForProfile(settings, binaryPath, profile)
		if err := WriteClaudeSettings(settingsPath, settings); err != nil {
			return fmt.Errorf("write settings: %w", err)
		}
		result.HooksUpgraded = needsUpgrade && !needsInstall
	}
	result.HooksInstalled = true
	return nil
}

// installTemplates installs template assets gated by the selected profile.
// AGENTS.md, CLAUDE.md, and plugin.json are installed for every profile
// (they're the lesson-capture interface). Template groups branch on profile.
//
// When the selected profile is lower than what's on disk, templates belonging
// to the higher profile would be pruned. To avoid silent data loss, this
// function refuses to prune without ConfirmPrune=true.
func installTemplates(repoRoot string, profile InitProfile, confirmPrune bool, result *InitResult) error {
	version := build.Version

	updated, err := UpdateAgentsMd(repoRoot)
	if err != nil {
		return fmt.Errorf("update AGENTS.md: %w", err)
	}
	result.AgentsMdUpdated = updated

	updated, err = EnsureClaudeMdReference(repoRoot)
	if err != nil {
		return fmt.Errorf("ensure CLAUDE.md reference: %w", err)
	}
	result.ClaudeMdUpdated = updated

	created, pluginUpdated, err := CreatePluginManifest(repoRoot, version)
	if err != nil {
		return fmt.Errorf("create plugin.json: %w", err)
	}
	result.PluginCreated = created
	result.PluginUpdated = pluginUpdated

	// Downgrade safety: if the expected set for this profile would delete
	// templates that exist on disk, require explicit acknowledgment.
	if !confirmPrune {
		if stale := detectOutOfProfileTemplates(repoRoot, profile); len(stale) > 0 {
			return fmt.Errorf(
				"profile %q would prune %d existing template path(s) (e.g. %s); "+
					"re-run with ConfirmPrune=true (CLI: --confirm-prune) to proceed",
				profile, len(stale), firstN(stale, 3))
		}
	}

	stack := DetectStack(repoRoot)
	return installTemplateGroups(repoRoot, version, stack, profile, result)
}

// firstN returns a comma-separated preview of up to n elements.
func firstN(ss []string, n int) string {
	if len(ss) > n {
		ss = ss[:n]
	}
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

// installTemplateGroups installs agent, command, skill, role skill, and doc templates,
// gated by profile. Stack info substitutes quality gate placeholders.
//
// Profile gating:
//   - ProfileMinimal:  no template groups run
//   - ProfileWorkflow: agents, commands, phase skills, role skills, doc templates
//   - ProfileFull:     all groups + research tree
//
// The prune step always runs so that downgrades clean up what's no longer
// in the selected profile's expected set. (Downgrade safety is enforced at
// the installTemplates layer.)
func installTemplateGroups(repoRoot string, version string, stack StackInfo, profile InitProfile, result *InitResult) error {
	type installFunc struct {
		fn      func() (int, int, error)
		setN    func(int)
		setU    func(int)
		name    string
		minProf InitProfile
	}
	groups := []installFunc{
		{func() (int, int, error) { return InstallAgentTemplates(repoRoot) },
			func(n int) { result.AgentsInstalled = n }, func(u int) { result.AgentsUpdated = u }, "agent templates", ProfileWorkflow},
		{func() (int, int, error) { return InstallWorkflowCommands(repoRoot) },
			func(n int) { result.CommandsInstalled = n }, func(u int) { result.CommandsUpdated = u }, "workflow commands", ProfileWorkflow},
		{func() (int, int, error) { return InstallPhaseSkills(repoRoot, stack) },
			func(n int) { result.SkillsInstalled = n }, func(u int) { result.SkillsUpdated = u }, "phase skills", ProfileWorkflow},
		{func() (int, int, error) { return InstallAgentRoleSkills(repoRoot) },
			func(n int) { result.RoleSkillsInstalled = n }, func(u int) { result.RoleSkillsUpdated = u }, "agent role skills", ProfileWorkflow},
		{func() (int, int, error) { return InstallDocTemplates(repoRoot, version, stack) },
			func(n int) { result.DocsInstalled = n }, func(u int) { result.DocsUpdated = u }, "doc templates", ProfileWorkflow},
		{func() (int, int, error) { return InstallResearchDocs(repoRoot) },
			func(n int) { result.ResearchInstalled = n }, func(u int) { result.ResearchUpdated = u }, "research docs", ProfileFull},
	}

	for _, g := range groups {
		if !profileIncludes(g.minProf, profile) {
			continue
		}
		n, u, err := g.fn()
		if err != nil {
			return fmt.Errorf("install %s: %w", g.name, err)
		}
		g.setN(n)
		g.setU(u)
	}

	pruned, err := PruneForProfile(repoRoot, profile)
	if err != nil {
		return fmt.Errorf("prune stale templates: %w", err)
	}
	result.TemplatesPruned = pruned

	if profileIncludes(ProfileWorkflow, profile) {
		if err := CompileSkillsIndex(repoRoot); err != nil {
			return fmt.Errorf("compile skills index: %w", err)
		}
	}
	return nil
}

// InitRepo initializes compound-agent in a repository.
// Creates .claude/ structure, lessons index, and optionally installs hooks.
//
// The profile (opts.Profile) gates which template groups and hooks are
// installed. Invalid profiles error BEFORE any filesystem changes.
func InitRepo(repoRoot string, opts InitOptions) (*InitResult, error) {
	// Validate profile BEFORE any filesystem writes so callers can recover
	// cleanly from typos without leaving half-written state.
	if err := validateProfile(opts.Profile); err != nil {
		return nil, err
	}
	opts.Profile = resolveProfile(opts.Profile)

	if err := preflightHarnessTargets(repoRoot, opts); err != nil {
		return nil, err
	}

	result := &InitResult{Success: true}
	if err := initNeutralStorage(repoRoot, result); err != nil {
		return nil, err
	}

	// installClaude is true when no harness targets are listed (default,
	// byte-identical to before this flag) or when claude is explicitly listed.
	installClaude := len(opts.Targets) == 0 || harnessListed(opts.Targets, HarnessClaude)

	if installClaude {
		if err := installClaudeTarget(repoRoot, opts, result); err != nil {
			return nil, err
		}
	}

	if len(opts.Targets) > 0 {
		if err := installHarnessTargets(repoRoot, opts, result); err != nil {
			return nil, err
		}
		result.Targets = opts.Targets
	}
	if err := installBundledSkills(repoRoot, opts, result); err != nil {
		return nil, err
	}

	return result, nil
}

func preflightHarnessTargets(repoRoot string, opts InitOptions) error {
	// Validate harness targets BEFORE any filesystem writes so an unknown
	// target leaves no half-written state.
	for _, target := range opts.Targets {
		if !isValidHarness(target) {
			return fmt.Errorf(
				"unknown harness target %q (valid: %s)", target, harnessTargetList())
		}
	}
	if err := preflightBundledSkills(repoRoot, opts); err != nil {
		return err
	}
	if harnessListed(opts.Targets, HarnessCodex) {
		if err := preflightCodex(repoRoot, opts); err != nil {
			return err
		}
	}

	return nil
}

// installClaudeTarget performs the default .claude install (directories, hooks,
// templates). This is the unchanged legacy path; routing claude through it keeps
// the default and `--harness claude` byte-identical.
func installClaudeTarget(repoRoot string, opts InitOptions, result *InitResult) error {
	if err := initClaudeDirectories(repoRoot, result); err != nil {
		return err
	}
	if !opts.SkipHooks {
		if err := initHooks(repoRoot, opts.BinaryPath, opts.Profile, result); err != nil {
			return err
		}
	}
	if !opts.SkipTemplates {
		if err := installTemplates(repoRoot, opts.Profile, opts.ConfirmPrune, result); err != nil {
			return err
		}
	}
	return nil
}

// installHarnessTargets dispatches the non-claude harness installers. Claude is
// handled separately by installClaudeTarget.
func installHarnessTargets(repoRoot string, opts InitOptions, result *InitResult) error {
	for _, target := range opts.Targets {
		var err error
		switch target {
		case HarnessClaude:
			// Already installed via installClaudeTarget.
		case HarnessGoose:
			err = installGoose(repoRoot, opts.BinaryPath, result)
		case HarnessCodex:
			err = installCodex(repoRoot, opts, result)
		case HarnessAgy:
			err = installAgy(repoRoot, result)
		default:
			err = fmt.Errorf("unknown harness target %q", target)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// harnessListed reports whether target appears in the list.
func harnessListed(targets []HarnessTarget, target HarnessTarget) bool {
	for _, t := range targets {
		if t == target {
			return true
		}
	}
	return false
}

// ArtifactRootPath returns the absolute path to the artifact root directory.
func ArtifactRootPath(repoRoot string) string {
	return filepath.Join(repoRoot, ArtifactRoot)
}

// ArtifactLogPath returns the absolute path to the agent logs directory.
func ArtifactLogPath(repoRoot string) string {
	return filepath.Join(repoRoot, ArtifactRoot, ArtifactLogDir)
}

// EnsureRootGitignore ignores neutral runtime/cache artifacts while keeping
// durable lessons JSONL files visible to Git.
func EnsureRootGitignore(repoRoot string) error {
	gitignorePath := filepath.Join(repoRoot, ".gitignore")
	if _, err := layout.SafePathExists(repoRoot, gitignorePath); err != nil {
		return fmt.Errorf("inspect root .gitignore: %w", err)
	}

	marker := "# compound-agent managed"
	patterns := marker + "\n" +
		ArtifactRoot + "/*\n" +
		"!" + ArtifactRoot + "/lessons/\n" +
		ArtifactRoot + "/lessons/*\n" +
		"!" + ArtifactRoot + "/lessons/*.jsonl\n"

	existing, err := os.ReadFile(gitignorePath)
	if err == nil {
		content := string(existing)
		if strings.Contains(content, marker) {
			// Already has marker — check if it has stale individual entries and update
			return updateRootGitignoreBlock(gitignorePath, content, marker, patterns)
		}
		// Append our block
		combined := strings.TrimRight(content, "\n") + "\n\n" + patterns
		return os.WriteFile(gitignorePath, []byte(combined), 0644)
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("read root .gitignore: %w", err)
	}

	return os.WriteFile(gitignorePath, []byte(patterns), 0644)
}

// updateRootGitignoreBlock replaces the existing compound-agent managed block with the new one.
// This handles migration from stale individual entries (agent_logs/, infinity-loop.sh, etc.)
// to the selective harness-neutral layout entries.
func updateRootGitignoreBlock(path, content, marker, newBlock string) error {
	idx := strings.Index(content, marker)
	if idx < 0 {
		return nil
	}

	// Extract the existing managed block (from marker to next blank line or EOF)
	rest := content[idx:]
	endIdx := strings.Index(rest, "\n\n")

	var existingBlock string
	if endIdx >= 0 {
		existingBlock = rest[:endIdx+1] // include trailing \n
	} else {
		existingBlock = strings.TrimRight(rest, "\n") + "\n"
	}

	// If the block already matches, no-op
	if existingBlock == newBlock {
		return nil
	}

	// Replace the old block with the new one
	updated := content[:idx] + newBlock
	if endIdx >= 0 {
		updated += rest[endIdx+1:] // skip the first \n of \n\n, keep the rest
	}

	return os.WriteFile(path, []byte(updated), 0644)
}

// MigrateLegacyArtifacts detects and moves legacy artifacts from the project root
// into .compound-agent/. Prints a notice for each migrated item.
// If both legacy and new locations exist, skips with a warning.
func MigrateLegacyArtifacts(repoRoot string) error {
	artifactRoot := ArtifactRootPath(repoRoot)
	if err := validateLegacyArtifacts(repoRoot); err != nil {
		return err
	}

	// Ensure artifact root exists
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		return fmt.Errorf("create artifact root: %w", err)
	}

	for _, item := range legacyArtifactItems() {
		legacyPath := filepath.Join(repoRoot, item.legacy)
		destPath := filepath.Join(artifactRoot, item.dest)

		// Check if legacy exists
		if _, err := os.Stat(legacyPath); os.IsNotExist(err) {
			continue
		}

		// Check for conflict: both exist
		if _, err := os.Stat(destPath); err == nil {
			fmt.Fprintf(os.Stderr, "⚠ Skipping migration of %s: both %s and %s exist\n",
				item.legacy, legacyPath, destPath)
			continue
		}

		// Ensure destination parent exists
		if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
			return fmt.Errorf("create destination dir for %s: %w", item.legacy, err)
		}

		// Move
		if err := os.Rename(legacyPath, destPath); err != nil {
			return fmt.Errorf("migrate %s: %w", item.legacy, err)
		}
		fmt.Fprintf(os.Stderr, "✓ Migrated %s → %s/%s\n", item.legacy, ArtifactRoot, item.dest)
	}

	return nil
}

type legacyArtifactItem struct {
	legacy string
	dest   string
}

func legacyArtifactItems() []legacyArtifactItem {
	return []legacyArtifactItem{
		{"agent_logs", ArtifactLogDir},
		{"infinity-loop.sh", "infinity-loop.sh"},
		{"polish-loop.sh", "polish-loop.sh"},
		{filepath.Join(".claude", ".ca-phase-state.json"), ".ca-phase-state.json"},
		{filepath.Join(".claude", ".ca-failure-state.json"), ".ca-failure-state.json"},
		{filepath.Join(".claude", ".ca-read-state.json"), ".ca-read-state.json"},
	}
}

func validateLegacyArtifacts(repoRoot string) error {
	artifactRoot := ArtifactRootPath(repoRoot)
	for _, item := range legacyArtifactItems() {
		for _, path := range []string{
			filepath.Join(repoRoot, item.legacy),
			filepath.Join(artifactRoot, item.dest),
		} {
			if _, err := layout.SafePathExists(repoRoot, path); err != nil {
				return fmt.Errorf("inspect migration path %s: %w", path, err)
			}
		}
	}
	return nil
}

// EnsureGitignore creates or updates .claude/.gitignore with required patterns.
func EnsureGitignore(repoRoot string) error {
	gitignorePath := filepath.Join(repoRoot, ".claude", ".gitignore")
	if _, err := layout.SafePathExists(repoRoot, gitignorePath); err != nil {
		return fmt.Errorf("inspect .claude/.gitignore: %w", err)
	}

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(gitignorePath), 0755); err != nil {
		return err
	}

	marker := "# compound-agent managed"
	patterns := marker + `
.cache/
*.sqlite
*.sqlite-shm
*.sqlite-wal
.ca-hints-shown
skills/compound/skills_index.json
`

	// If gitignore exists, check for our marker
	existing, err := os.ReadFile(gitignorePath)
	if err == nil {
		if strings.Contains(string(existing), marker) {
			return nil // Already has our patterns
		}
		// Append our patterns to existing content
		combined := strings.TrimRight(string(existing), "\n") + "\n" + patterns
		return os.WriteFile(gitignorePath, []byte(combined), 0644)
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("read .gitignore: %w", err)
	}

	return os.WriteFile(gitignorePath, []byte(patterns), 0644)
}
