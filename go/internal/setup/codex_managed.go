package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nathandelacretaz/compound-agent/internal/layout"
	"github.com/nathandelacretaz/compound-agent/internal/setup/templates"
	"github.com/nathandelacretaz/compound-agent/internal/util"
)

const (
	codexHooksDescription = "Load Compound Agent memory into trusted Codex sessions."
	codexHookMarker       = "CA_MANAGED_HOOK=compound-agent-v1"
	codexHookMarkerWin    = "CA_MANAGED_HOOK='compound-agent-v1'"
)

// HasCodexHooks reports whether the project hooks manifest contains at least
// one exact Compound Agent managed hook entry.
func HasCodexHooks(repoRoot string) bool {
	path := filepath.Join(repoRoot, ".codex", "hooks.json")
	exists, err := layout.SafePathExists(repoRoot, path)
	if err != nil || !exists {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return false
	}
	hooks, err := hooksObject(document)
	if err != nil {
		return false
	}
	for _, hookType := range []string{"SessionStart", "UserPromptSubmit"} {
		groups, ok := hooks[hookType].([]any)
		if !ok || !containsManagedCodexHook(groups) {
			return false
		}
	}
	return true
}

func containsManagedCodexHook(groups []any) bool {
	for _, group := range groups {
		object, ok := group.(map[string]any)
		if !ok {
			continue
		}
		entries, ok := object["hooks"].([]any)
		if !ok {
			continue
		}
		for _, entry := range entries {
			if isManagedCodexHookEntry(entry) {
				return true
			}
		}
	}
	return false
}

// InstalledCodexSkills returns installed, byte-identical Compound Agent Codex
// skills in stable name order.
func InstalledCodexSkills(repoRoot string) []SkillEntry {
	templatesByName := templates.CodexSkillTemplates()
	names := make([]string, 0, len(templatesByName))
	for name := range templatesByName {
		names = append(names, name)
	}
	sort.Strings(names)
	installed := make([]SkillEntry, 0, len(names))
	for _, name := range names {
		rel := filepath.Join(".agents", "skills", name, "SKILL.md")
		if !isVerifiedCodexTemplate(repoRoot, rel, templatesByName[name]) {
			continue
		}
		skillName, description, phase := extractFrontmatter(templatesByName[name])
		installed = append(installed, SkillEntry{
			Name:        skillName,
			Description: description,
			Phase:       phase,
			Dir:         name,
		})
	}
	return installed
}

func codexTemplateFiles(profile InitProfile) map[string]string {
	files := map[string]string{
		filepath.Join(".codex", "config.toml"): templates.CodexConfig(),
	}
	if !profileIncludes(ProfileWorkflow, profile) {
		return files
	}
	for name, content := range templates.CodexAgentTemplates() {
		files[filepath.Join(".codex", "agents", name)] = content
	}
	for name, content := range templates.CodexSkillTemplates() {
		files[filepath.Join(".agents", "skills", name, "SKILL.md")] = content
	}
	return files
}

func codexWorkflowFiles() map[string]string {
	files := make(map[string]string)
	for name, content := range templates.CodexAgentTemplates() {
		files[filepath.Join(".codex", "agents", name)] = content
	}
	for name, content := range templates.CodexSkillTemplates() {
		files[filepath.Join(".agents", "skills", name, "SKILL.md")] = content
	}
	return files
}

func sortedCodexTemplatePaths(files map[string]string) []string {
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

//nolint:cyclop // Preflight intentionally checks every managed collision before writes.
func preflightCodex(repoRoot string, opts InitOptions) error {
	if !opts.SkipHooks {
		if opts.BinaryPath == "" || !filepath.IsAbs(opts.BinaryPath) {
			return errors.New("codex hooks require a resolved absolute ca binary path; use --skip-hooks if unavailable")
		}
		if err := preflightCodexHooks(repoRoot, opts.BinaryPath); err != nil {
			return err
		}
	}
	if opts.SkipTemplates {
		return nil
	}
	if opts.Profile == ProfileMinimal && !opts.ConfirmPrune {
		for rel, expected := range codexWorkflowFiles() {
			if isVerifiedCodexTemplate(repoRoot, rel, expected) {
				return fmt.Errorf("codex workflow templates are installed; rerun with --confirm-prune to downgrade to minimal")
			}
		}
	}
	if err := validateOptionalPathType(repoRoot, filepath.Join(repoRoot, "AGENTS.md"), false); err != nil {
		return fmt.Errorf("inspect AGENTS.md: %w", err)
	}
	files := codexTemplateFiles(opts.Profile)
	for _, rel := range sortedCodexTemplatePaths(files) {
		want := files[rel]
		path := filepath.Join(repoRoot, rel)
		exists, err := layout.SafePathExists(repoRoot, path)
		if err != nil {
			return fmt.Errorf("inspect Codex managed path %s: %w", rel, err)
		}
		if !exists {
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read Codex managed path %s: %w", rel, err)
		}
		if string(got) != want {
			return fmt.Errorf("refusing to overwrite existing Codex path %s; move it aside or merge the Compound Agent template manually", rel)
		}
	}
	return nil
}

func pruneCodexWorkflow(repoRoot string, result *InitResult) error {
	files := codexWorkflowFiles()
	for _, rel := range sortedCodexTemplatePaths(files) {
		expected := files[rel]
		removed, err := removeVerifiedCodexTemplate(repoRoot, rel, expected)
		if err != nil {
			return fmt.Errorf("prune Codex workflow template %s: %w", rel, err)
		}
		if removed {
			result.TemplatesPruned++
		}
	}
	return nil
}

func preflightCodexHooks(repoRoot, binaryPath string) error {
	path := filepath.Join(repoRoot, ".codex", "hooks.json")
	exists, err := layout.SafePathExists(repoRoot, path)
	if err != nil {
		return fmt.Errorf("inspect Codex hooks.json: %w", err)
	}
	if !exists {
		return nil
	}
	existing, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read Codex hooks.json: %w", err)
	}
	_, _, err = mergeCodexHooks(existing, renderCodexHooks(binaryPath))
	if err != nil {
		return fmt.Errorf("merge Codex hooks.json: %w", err)
	}
	return nil
}

func writeCodexTemplate(repoRoot, rel, content string) (bool, error) {
	path := filepath.Join(repoRoot, rel)
	exists, err := layout.SafePathExists(repoRoot, path)
	if err != nil {
		return false, err
	}
	if exists {
		got, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		if string(got) != content {
			return false, fmt.Errorf("refusing to overwrite existing Codex path %s", rel)
		}
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := writeFileAtomic(path, []byte(content), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".compound-agent-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", path, err)
	}
	tempPath := file.Name()
	defer func() {
		_ = file.Close()
		_ = os.Remove(tempPath)
	}()
	if err := file.Chmod(perm); err != nil {
		return fmt.Errorf("set temp file mode for %s: %w", path, err)
	}
	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("write temp file for %s: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync temp file for %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close temp file for %s: %w", path, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

func renderCodexHooks(binaryPath string) string {
	return strings.NewReplacer(
		"{{BIN}}", jsonStringContent(util.ShellEscape(binaryPath)),
		"{{BIN_WINDOWS}}", jsonStringContent(powerShellEscape(binaryPath)),
	).Replace(templates.CodexHooksJSON())
}

//nolint:cyclop // The merge preserves arbitrary user hook groups while replacing ours.
func mergeCodexHooks(existing []byte, desired string) ([]byte, bool, error) {
	var current map[string]any
	if err := json.Unmarshal(existing, &current); err != nil {
		return nil, false, fmt.Errorf("parse existing hooks JSON: %w", err)
	}
	var managed map[string]any
	if err := json.Unmarshal([]byte(desired), &managed); err != nil {
		return nil, false, fmt.Errorf("parse managed hooks JSON: %w", err)
	}
	currentHooks, err := hooksObject(current)
	if err != nil {
		return nil, false, err
	}
	managedHooks, err := hooksObject(managed)
	if err != nil {
		return nil, false, err
	}
	for hookType, rawManaged := range managedHooks {
		managedGroups, ok := rawManaged.([]any)
		if !ok {
			return nil, false, fmt.Errorf("managed hook %s is not an array", hookType)
		}
		var kept []any
		if rawCurrent, ok := currentHooks[hookType]; ok {
			currentGroups, ok := rawCurrent.([]any)
			if !ok {
				return nil, false, fmt.Errorf("existing hook %s is not an array", hookType)
			}
			for _, group := range currentGroups {
				stripped, _, empty, err := stripManagedCodexHookEntries(group)
				if err != nil {
					return nil, false, fmt.Errorf("inspect existing hook %s: %w", hookType, err)
				}
				if !empty {
					kept = append(kept, stripped)
				}
			}
		}
		currentHooks[hookType] = append(kept, managedGroups...)
	}
	if _, exists := current["description"]; !exists {
		current["description"] = codexHooksDescription
	}
	out, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return nil, false, err
	}
	out = append(out, '\n')
	return out, string(out) != string(existing), nil
}

func hooksObject(document map[string]any) (map[string]any, error) {
	raw, exists := document["hooks"]
	if !exists {
		hooks := make(map[string]any)
		document["hooks"] = hooks
		return hooks, nil
	}
	hooks, ok := raw.(map[string]any)
	if !ok {
		return nil, errors.New("hooks field is not an object")
	}
	return hooks, nil
}

//nolint:cyclop // Exact ownership matching intentionally checks the complete hook signature.
func isManagedCodexHookEntry(entry any) bool {
	hook, ok := entry.(map[string]any)
	if !ok {
		return false
	}
	if hook["type"] != "command" {
		return false
	}
	status, _ := hook["statusMessage"].(string)
	command, _ := hook["command"].(string)
	windowsCommand, _ := hook["commandWindows"].(string)
	timeout, _ := hook["timeout"].(float64)
	contextLimit, _ := hook["additionalContextLimit"].(float64)
	if !strings.Contains(command, codexHookMarker) || !strings.Contains(windowsCommand, codexHookMarkerWin) {
		return false
	}
	switch status {
	case "Loading Compound Agent memory":
		return timeout == 20 && contextLimit == 6000 &&
			strings.Contains(command, " prime ") && strings.Contains(windowsCommand, " prime ")
	case "Checking Compound Agent memory":
		return timeout == 10 && contextLimit == 2500 &&
			strings.Contains(command, " hooks run user-prompt ") &&
			strings.Contains(windowsCommand, " hooks run user-prompt ")
	default:
		return false
	}
}

func stripManagedCodexHookEntries(group any) (any, bool, bool, error) {
	object, ok := group.(map[string]any)
	if !ok {
		return group, false, false, nil
	}
	rawHooks, exists := object["hooks"]
	if !exists {
		return group, false, false, nil
	}
	hooks, ok := rawHooks.([]any)
	if !ok {
		return nil, false, false, errors.New("hook group hooks field is not an array")
	}
	kept := make([]any, 0, len(hooks))
	changed := false
	for _, hook := range hooks {
		if isManagedCodexHookEntry(hook) {
			changed = true
			continue
		}
		kept = append(kept, hook)
	}
	if !changed {
		return group, false, false, nil
	}
	if len(kept) == 0 {
		return nil, true, true, nil
	}
	object["hooks"] = kept
	return object, true, false, nil
}

//nolint:cyclop,funlen // Removal distinguishes shared, managed-only, and malformed manifests.
func removeManagedCodexHooks(existing []byte) ([]byte, bool, bool, error) {
	var document map[string]any
	if err := json.Unmarshal(existing, &document); err != nil {
		return nil, false, false, fmt.Errorf("parse hooks JSON: %w", err)
	}
	hooks, err := hooksObject(document)
	if err != nil {
		return nil, false, false, err
	}
	changed := false
	for _, hookType := range []string{"SessionStart", "UserPromptSubmit"} {
		raw, exists := hooks[hookType]
		if !exists {
			continue
		}
		groups, ok := raw.([]any)
		if !ok {
			return nil, false, false, fmt.Errorf("existing hook %s is not an array", hookType)
		}
		kept := make([]any, 0, len(groups))
		groupChanged := false
		for _, group := range groups {
			stripped, entryChanged, empty, err := stripManagedCodexHookEntries(group)
			if err != nil {
				return nil, false, false, fmt.Errorf("inspect existing hook %s: %w", hookType, err)
			}
			if entryChanged {
				changed = true
				groupChanged = true
			}
			if empty {
				continue
			}
			kept = append(kept, stripped)
		}
		if !groupChanged {
			continue
		}
		if len(kept) == 0 {
			delete(hooks, hookType)
		} else {
			hooks[hookType] = kept
		}
	}
	if !changed {
		return existing, false, false, nil
	}
	if document["description"] == codexHooksDescription {
		delete(document, "description")
	}
	deleteFile := len(hooks) == 0 && len(document) == 1
	if deleteFile {
		return nil, true, true, nil
	}
	out, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, false, false, err
	}
	return append(out, '\n'), true, false, nil
}

func removeVerifiedCodexTemplate(repoRoot, rel, expected string) (bool, error) {
	path := filepath.Join(repoRoot, rel)
	exists, err := layout.SafePathExists(repoRoot, path)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if string(data) != expected {
		return false, nil
	}
	return removeIfPresent(path)
}

func isVerifiedCodexTemplate(repoRoot, rel, expected string) bool {
	path := filepath.Join(repoRoot, rel)
	exists, err := layout.SafePathExists(repoRoot, path)
	if err != nil || !exists {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && string(data) == expected
}
