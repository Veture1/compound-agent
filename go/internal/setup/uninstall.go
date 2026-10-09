package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nathandelacretaz/compound-agent/internal/layout"
	"github.com/nathandelacretaz/compound-agent/internal/setup/templates"
)

// UninstallMode selects the tier of uninstall.
type UninstallMode int

const (
	// UninstallHooksOnly removes only the managed hooks from settings.json.
	// Templates, lessons, runtime state, and marker sections are preserved.
	UninstallHooksOnly UninstallMode = iota

	// UninstallTemplates additionally removes the compound/ template dirs and
	// .claude/plugin.json.
	UninstallTemplates

	// UninstallAll additionally removes known .compound-agent/ runtime state and
	// strips compound-agent marker blocks from AGENTS.md, .claude/CLAUDE.md,
	// root .gitignore, and .claude/.gitignore. NEVER touches either lessons
	// directory or .claude/compound-agent.json (user-owned data/config).
	UninstallAll
)

// UninstallOptions controls what Uninstall removes.
type UninstallOptions struct {
	Mode UninstallMode
}

// UninstallResult reports what was removed.
type UninstallResult struct {
	HooksRemoved     bool
	TemplatesRemoved []string // compound/ template paths removed
	RuntimeRemoved   bool     // known .compound-agent runtime entries removed
	MarkersStripped  []string // files from which compound-agent blocks were stripped
	Empty            bool     // true when nothing was found to uninstall
}

// Uninstall reverses the effect of InitRepo for the selected mode.
// Lessons data in canonical and legacy locations, plus the user config at
// .claude/compound-agent.json, are ALWAYS preserved.
func Uninstall(repoRoot string, opts UninstallOptions) (*UninstallResult, error) {
	result := &UninstallResult{}

	if err := uninstallHooks(repoRoot, result); err != nil {
		return nil, err
	}
	if opts.Mode >= UninstallTemplates {
		if err := uninstallTemplates(repoRoot, result); err != nil {
			return nil, err
		}
	}
	if opts.Mode >= UninstallAll {
		if err := uninstallRuntimeAndMarkers(repoRoot, result); err != nil {
			return nil, err
		}
	}

	result.Empty = !result.HooksRemoved &&
		len(result.TemplatesRemoved) == 0 &&
		!result.RuntimeRemoved &&
		len(result.MarkersStripped) == 0
	return result, nil
}

// uninstallHooks removes the managed compound-agent hooks from settings.json.
func uninstallHooks(repoRoot string, result *UninstallResult) error {
	if err := uninstallClaudeHooks(repoRoot, result); err != nil {
		return err
	}
	return uninstallCodexHooks(repoRoot, result)
}

func uninstallClaudeHooks(repoRoot string, result *UninstallResult) error {
	settingsPath := filepath.Join(repoRoot, ".claude", "settings.json")
	settingsExists, err := layout.SafePathExists(repoRoot, settingsPath)
	if err != nil {
		return fmt.Errorf("inspect settings: %w", err)
	}
	if settingsExists {
		settings, err := ReadClaudeSettings(settingsPath)
		if err != nil {
			return fmt.Errorf("read settings: %w", err)
		}
		if RemoveAllHooks(settings) {
			if err := WriteClaudeSettings(settingsPath, settings); err != nil {
				return fmt.Errorf("write settings: %w", err)
			}
			result.HooksRemoved = true
		}
	}
	return nil
}

func uninstallCodexHooks(repoRoot string, result *UninstallResult) error {
	codexHooks := filepath.Join(repoRoot, ".codex", "hooks.json")
	exists, err := layout.SafePathExists(repoRoot, codexHooks)
	if err != nil {
		return fmt.Errorf("inspect .codex/hooks.json: %w", err)
	}
	if !exists {
		return nil
	}
	existing, err := os.ReadFile(codexHooks)
	if err != nil {
		return fmt.Errorf("read .codex/hooks.json: %w", err)
	}
	content, changed, deleteFile, err := removeManagedCodexHooks(existing)
	if err != nil {
		return fmt.Errorf("remove managed Codex hooks: %w", err)
	}
	if !changed {
		return nil
	}
	if deleteFile {
		if _, err := removeIfPresent(codexHooks); err != nil {
			return fmt.Errorf("remove .codex/hooks.json: %w", err)
		}
	} else if err := writeFileAtomic(codexHooks, content, 0o644); err != nil {
		return fmt.Errorf("write .codex/hooks.json: %w", err)
	}
	result.HooksRemoved = true
	return nil
}

// uninstallTemplates removes the compound/ template directories and plugin.json.
// Real I/O errors (permission denied, read-only FS) propagate so the user
// sees an actionable failure instead of a false-positive "removed" report.
func uninstallTemplates(repoRoot string, result *UninstallResult) error {
	removed, err := removeTemplateDirs(repoRoot)
	if err != nil {
		return err
	}
	result.TemplatesRemoved = removed

	pluginPath := filepath.Join(repoRoot, ".claude", "plugin.json")
	exists, err := layout.SafePathExists(repoRoot, pluginPath)
	if err != nil {
		return fmt.Errorf("inspect .claude/plugin.json: %w", err)
	}
	existed := false
	if exists {
		existed, err = removeIfPresent(pluginPath)
	}
	if err != nil {
		return fmt.Errorf("remove .claude/plugin.json: %w", err)
	}
	if existed {
		result.TemplatesRemoved = append(result.TemplatesRemoved, ".claude/plugin.json")
	}
	if err := uninstallCodexTemplates(repoRoot, result); err != nil {
		return err
	}
	bundled, err := removeBundledSkills(repoRoot, bundledSkillRoots([]HarnessTarget{HarnessClaude, HarnessCodex}))
	result.TemplatesRemoved = append(result.TemplatesRemoved, bundled...)
	return err
}

func uninstallCodexTemplates(repoRoot string, result *UninstallResult) error {
	files := codexTemplateFiles(ProfileWorkflow)
	for _, rel := range sortedCodexTemplatePaths(files) {
		expected := files[rel]
		removed, err := removeVerifiedCodexTemplate(repoRoot, rel, expected)
		if err != nil {
			return fmt.Errorf("remove %s: %w", rel, err)
		}
		if removed {
			result.TemplatesRemoved = append(result.TemplatesRemoved, rel)
		}
	}
	return nil
}

// uninstallRuntimeAndMarkers removes known runtime/cache entries while
// preserving durable lessons, then strips managed marker blocks.
func uninstallRuntimeAndMarkers(repoRoot string, result *UninstallResult) error {
	for _, rel := range neutralRuntimePaths() {
		path := filepath.Join(repoRoot, rel)
		exists, err := layout.SafePathExists(repoRoot, path)
		if err != nil {
			return fmt.Errorf("inspect runtime path %s: %w", path, err)
		}
		if !exists {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("remove runtime path %s: %w", path, err)
		}
		result.RuntimeRemoved = true
	}
	stripped, err := stripAllMarkers(repoRoot)
	if err != nil {
		return err
	}
	result.MarkersStripped = stripped
	return nil
}

// PlanUninstall reports what Uninstall would remove without touching anything.
// Used for the dry-run / confirmation message.
func PlanUninstall(repoRoot string, opts UninstallOptions) []string {
	plan := planHooks(repoRoot)
	if opts.Mode >= UninstallTemplates {
		plan = append(plan, planTemplates(repoRoot)...)
	}
	if opts.Mode >= UninstallAll {
		plan = append(plan, planRuntimeAndMarkers(repoRoot)...)
	}
	return plan
}

// planHooks returns a single-entry slice if any managed hook is present,
// or an empty slice otherwise. Hooks are reported as a single line rather
// than per-type because users care about "are hooks installed" more than
// "which hook types are installed".
func planHooks(repoRoot string) []string {
	if hasManagedCodexHooks(repoRoot) {
		return []string{"managed hooks in .codex/hooks.json"}
	}
	settingsPath := filepath.Join(repoRoot, ".claude", "settings.json")
	if exists, err := layout.SafePathExists(repoRoot, settingsPath); err != nil || !exists {
		return nil
	}
	settings, err := ReadClaudeSettings(settingsPath)
	if err != nil {
		return nil
	}
	hooksMap, ok := settings["hooks"].(map[string]any)
	if !ok {
		return nil
	}
	for _, spec := range managedHookSpecs {
		arr, ok := hooksMap[spec.hookType].([]any)
		if !ok {
			continue
		}
		if hasHookMarker(arr, spec.markers) {
			return []string{"managed hooks in .claude/settings.json"}
		}
	}
	return nil
}

func hasManagedCodexHooks(repoRoot string) bool {
	codexHooks := filepath.Join(repoRoot, ".codex", "hooks.json")
	if exists, err := layout.SafePathExists(repoRoot, codexHooks); err != nil || !exists {
		return false
	}
	data, err := os.ReadFile(codexHooks)
	if err != nil {
		return false
	}
	_, changed, _, err := removeManagedCodexHooks(data)
	return err == nil && changed
}

// planTemplates lists template paths that would be removed.
func planTemplates(repoRoot string) []string {
	var plan []string
	for _, rel := range templateDirsToRemove() {
		if exists, err := layout.SafePathExists(repoRoot, filepath.Join(repoRoot, rel)); err == nil && exists {
			plan = append(plan, rel+"/")
		}
	}
	if exists, err := layout.SafePathExists(repoRoot, filepath.Join(repoRoot, ".claude", "plugin.json")); err == nil && exists {
		plan = append(plan, ".claude/plugin.json")
	}
	files := codexTemplateFiles(ProfileWorkflow)
	for _, rel := range sortedCodexTemplatePaths(files) {
		expected := files[rel]
		if isVerifiedCodexTemplate(repoRoot, rel, expected) {
			plan = append(plan, rel)
		}
	}
	plan = append(plan, planBundledSkills(repoRoot)...)
	return plan
}

// planRuntimeAndMarkers lists runtime dir + files with managed marker blocks.
func planRuntimeAndMarkers(repoRoot string) []string {
	var plan []string
	for _, rel := range neutralRuntimePaths() {
		if exists, err := layout.SafePathExists(repoRoot, filepath.Join(repoRoot, rel)); err == nil && exists {
			plan = append(plan, rel+" (runtime/cache state)")
		}
	}
	for _, f := range markerFiles() {
		path := filepath.Join(repoRoot, f)
		if exists, safeErr := layout.SafePathExists(repoRoot, path); safeErr != nil || !exists {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if containsAnyMarker(string(data)) {
			plan = append(plan, fmt.Sprintf("%s (compound-agent markers)", f))
		}
	}
	return plan
}

func neutralRuntimePaths() []string {
	return []string{
		filepath.Join(ArtifactRoot, ".cache"),
		filepath.Join(ArtifactRoot, ArtifactLogDir),
		filepath.Join(ArtifactRoot, "infinity-loop.sh"),
		filepath.Join(ArtifactRoot, "polish-loop.sh"),
		filepath.Join(ArtifactRoot, ".ca-phase-state.json"),
		filepath.Join(ArtifactRoot, ".ca-failure-state.json"),
		filepath.Join(ArtifactRoot, ".ca-read-state.json"),
	}
}

// --- helpers ---

func templateDirsToRemove() []string {
	return []string{
		".claude/agents/compound",
		".claude/commands/compound",
		".claude/skills/compound",
		"docs/compound",
	}
}

func removeTemplateDirs(repoRoot string) ([]string, error) {
	var removed []string
	for _, rel := range templateDirsToRemove() {
		full := filepath.Join(repoRoot, rel)
		exists, err := layout.SafePathExists(repoRoot, full)
		if err != nil {
			return removed, fmt.Errorf("inspect %s: %w", rel, err)
		}
		if !exists {
			continue
		}
		info, err := os.Stat(full)
		if err != nil {
			return removed, fmt.Errorf("inspect %s: %w", rel, err)
		}
		if !info.IsDir() {
			continue
		}
		if err := os.RemoveAll(full); err != nil {
			return removed, fmt.Errorf("remove %s: %w", rel, err)
		}
		removed = append(removed, rel)
	}
	return removed, nil
}

// removeIfPresent removes path, suppressing ErrNotExist. Returns
// (existed, err):
//   - (true,  nil)   on successful removal
//   - (false, nil)   when the file was absent (idempotent no-op)
//   - (false, err)   on any real I/O error (permission, read-only FS, etc.)
//
// Callers should propagate err so users see actionable failures instead of a
// false-positive "removed" report.
func removeIfPresent(path string) (bool, error) {
	err := os.Remove(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func markerFiles() []string {
	return []string{
		"AGENTS.md",
		".claude/CLAUDE.md",
		".gitignore",
		".claude/.gitignore",
	}
}

// stripAllMarkers removes compound-agent-managed blocks from marker files.
// Files that end up empty after stripping are deleted.
func stripAllMarkers(repoRoot string) ([]string, error) {
	var stripped []string
	for _, rel := range markerFiles() {
		path := filepath.Join(repoRoot, rel)
		exists, safeErr := layout.SafePathExists(repoRoot, path)
		if safeErr != nil {
			return stripped, fmt.Errorf("inspect %s: %w", rel, safeErr)
		}
		if !exists {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		before := string(data)
		after := stripMarkers(before)
		if after == before {
			continue
		}
		stripped = append(stripped, rel)
		if strings.TrimSpace(after) == "" {
			_ = os.Remove(path)
			continue
		}
		if err := os.WriteFile(path, []byte(after), 0644); err != nil {
			return stripped, fmt.Errorf("write %s: %w", rel, err)
		}
	}
	return stripped, nil
}

// stripMarkers removes every known compound-agent-managed block from s.
// Blocks are delimited by start/end comment markers (see templates/embed.go).
func stripMarkers(s string) string {
	for _, pair := range markerPairs() {
		s = removeBlockBetween(s, pair.start, pair.end)
	}
	// Also drop the "# compound-agent managed" block in .gitignore files
	// (used in root .gitignore and .claude/.gitignore).
	s = removeGitignoreBlock(s)
	return s
}

type markerPair struct{ start, end string }

func markerPairs() []markerPair {
	return []markerPair{
		{templates.AgentsSectionStartMarker, templates.AgentsSectionEndMarker},
		{templates.ClaudeRefStartMarker, templates.ClaudeRefEndMarker},
		{templates.AntigravityStartMarker, templates.AntigravityEndMarker},
	}
}

// removeBlockBetween deletes the substring from the first occurrence of start
// through the first subsequent end marker (inclusive). Adjacent newlines
// surrounding the block are normalized to avoid leaving double blank lines.
func removeBlockBetween(s, start, end string) string {
	for {
		i := strings.Index(s, start)
		if i < 0 {
			return s
		}
		rest := s[i+len(start):]
		j := strings.Index(rest, end)
		if j < 0 {
			// Unbalanced marker — delete from start to end-of-string as a best-effort cleanup.
			return strings.TrimRight(s[:i], "\n") + "\n"
		}
		endIdx := i + len(start) + j + len(end)
		// Consume one trailing newline if present.
		if endIdx < len(s) && s[endIdx] == '\n' {
			endIdx++
		}
		// Consume a preceding newline if the resulting join would be double-blank.
		prefix := s[:i]
		if strings.HasSuffix(prefix, "\n\n") {
			prefix = prefix[:len(prefix)-1]
		}
		s = prefix + s[endIdx:]
	}
}

// removeGitignoreBlock drops the "# compound-agent managed" block from a
// .gitignore-style file. The block starts with the marker line and runs
// until a blank line or end of file.
func removeGitignoreBlock(s string) string {
	const marker = "# compound-agent managed"
	idx := strings.Index(s, marker)
	if idx < 0 {
		return s
	}
	// Walk back to start of the marker line.
	start := idx
	for start > 0 && s[start-1] != '\n' {
		start--
	}
	rest := s[start:]
	blankIdx := strings.Index(rest, "\n\n")
	var end int
	if blankIdx >= 0 {
		end = start + blankIdx + 1 // keep the first \n, drop until the second
	} else {
		end = len(s)
	}
	prefix := strings.TrimRight(s[:start], "\n")
	suffix := s[end:]
	if prefix == "" {
		return strings.TrimLeft(suffix, "\n")
	}
	if suffix == "" {
		return prefix + "\n"
	}
	return prefix + "\n" + strings.TrimLeft(suffix, "\n")
}

func containsAnyMarker(s string) bool {
	for _, pair := range markerPairs() {
		if strings.Contains(s, pair.start) {
			return true
		}
	}
	return strings.Contains(s, "# compound-agent managed")
}
