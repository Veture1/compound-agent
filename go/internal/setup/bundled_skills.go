package setup

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/nathandelacretaz/compound-agent/internal/layout"
	"github.com/nathandelacretaz/compound-agent/internal/setup/templates"
)

// bundledSkillRoots deduplicates roots shared by the non-Claude harnesses.
func bundledSkillRoots(targets []HarnessTarget) []string {
	var roots []string
	if len(targets) == 0 || harnessListed(targets, HarnessClaude) {
		roots = append(roots, filepath.Join(".claude", "skills"))
	}
	for _, target := range targets {
		if target != HarnessClaude {
			roots = append(roots, filepath.Join(".agents", "skills"))
			break
		}
	}
	return roots
}

func bundledSkillPaths(roots []string) map[string]string {
	bundle := templates.BundledSkillFiles()
	files := make(map[string]string, len(bundle)*len(roots))
	for _, root := range roots {
		for rel, content := range bundle {
			files[filepath.Join(root, filepath.FromSlash(rel))] = content
		}
	}
	return files
}

// preflightBundledSkills checks all roots before storage or harness writes.
func preflightBundledSkills(repoRoot string, opts InitOptions) error {
	if opts.SkipTemplates {
		return nil
	}
	files := bundledSkillPaths(bundledSkillRoots(opts.Targets))
	for _, rel := range sortedCodexTemplatePaths(files) {
		path := filepath.Join(repoRoot, rel)
		exists, err := layout.SafePathExists(repoRoot, path)
		if err != nil {
			return fmt.Errorf("inspect bundled skill path %s: %w", rel, err)
		}
		if !exists {
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read bundled skill path %s: %w", rel, err)
		}
		if opts.Profile == ProfileMinimal {
			if string(got) == files[rel] && !opts.ConfirmPrune {
				return fmt.Errorf("bundled skills are installed; rerun with --confirm-prune to downgrade to minimal")
			}
			continue
		}
		if string(got) != files[rel] {
			return fmt.Errorf("refusing to overwrite existing bundled skill path %s; move it aside or merge the bundled template manually", rel)
		}
	}
	return nil
}

func installBundledSkills(repoRoot string, opts InitOptions, result *InitResult) error {
	if opts.SkipTemplates {
		return nil
	}
	roots := bundledSkillRoots(opts.Targets)
	if opts.Profile == ProfileMinimal {
		removed, err := removeBundledSkills(repoRoot, roots)
		result.BundledSkillsPruned = len(removed)
		return err
	}
	files := bundledSkillPaths(roots)
	for _, rel := range sortedCodexTemplatePaths(files) {
		created, err := writeCodexTemplate(repoRoot, rel, files[rel])
		if err != nil {
			return fmt.Errorf("install bundled skill path %s: %w", rel, err)
		}
		if created {
			result.FilesCreated = append(result.FilesCreated, filepath.Join(repoRoot, rel))
			if filepath.Base(rel) == "SKILL.md" {
				result.BundledSkillsInstalled++
			}
		}
	}
	return nil
}

func removeBundledSkills(repoRoot string, roots []string) ([]string, error) {
	files := bundledSkillPaths(roots)
	var removed []string
	for _, rel := range sortedCodexTemplatePaths(files) {
		didRemove, err := removeVerifiedCodexTemplate(repoRoot, rel, files[rel])
		if err != nil {
			return removed, fmt.Errorf("remove bundled skill path %s: %w", rel, err)
		}
		if didRemove {
			removed = append(removed, rel)
		}
	}
	return removed, nil
}

func planBundledSkills(repoRoot string) []string {
	files := bundledSkillPaths(bundledSkillRoots([]HarnessTarget{HarnessClaude, HarnessCodex}))
	var plan []string
	for _, rel := range sortedCodexTemplatePaths(files) {
		if isVerifiedCodexTemplate(repoRoot, rel, files[rel]) {
			plan = append(plan, filepath.ToSlash(rel))
		}
	}
	return plan
}
