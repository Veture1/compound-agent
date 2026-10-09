package setup

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nathandelacretaz/compound-agent/internal/setup/templates"
)

func bundledSkillTargets() []struct {
	name string
	root string
	opts InitOptions
} {
	return []struct {
		name string
		root string
		opts InitOptions
	}{
		{"claude", ".claude/skills", InitOptions{SkipHooks: true}},
		{"codex", ".agents/skills", InitOptions{SkipHooks: true, Targets: []HarnessTarget{HarnessCodex}}},
	}
}

func writeBundledFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertBundledFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(got) != want {
		t.Errorf("%s differs from expected bytes", path)
	}
}

func assertBundledAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("expected %s absent, stat error = %v", path, err)
	}
}

func TestBundledSkillsInstallAllFilesForWorkflowAndFull(t *testing.T) {
	files := templates.BundledSkillFiles()
	names := make(map[string]bool)
	for rel := range files {
		if strings.HasSuffix(rel, "/SKILL.md") {
			names[strings.TrimSuffix(rel, "/SKILL.md")] = true
		}
	}
	if len(names) != 38 {
		t.Fatalf("expected all 38 upstream skills, got %d", len(names))
	}
	for _, rel := range []string{"diagnosing-bugs/scripts/hitl-loop.template.sh", "git-guardrails-claude-code/scripts/block-dangerous-git.sh", "codebase-design/DESIGN-IT-TWICE.md", "setup-ts-deep-modules/dependency-cruiser.config.cjs", "teach/agents/openai.yaml"} {
		if _, ok := files[rel]; !ok {
			t.Fatalf("bundle missing upstream support file %s", rel)
		}
	}
	for name := range names {
		for _, metadata := range []string{"LICENSE", "SOURCE.md"} {
			if files[name+"/"+metadata] == "" {
				t.Fatalf("bundle missing %s/%s", name, metadata)
			}
		}
	}
	for _, target := range bundledSkillTargets() {
		for _, profile := range []InitProfile{ProfileWorkflow, ProfileFull} {
			t.Run(target.name+"/"+string(profile), func(t *testing.T) {
				repo := newHarnessRepo(t)
				opts := target.opts
				opts.Profile = profile
				if _, err := InitRepo(repo, opts); err != nil {
					t.Fatal(err)
				}
				for rel, want := range files {
					assertBundledFile(t, filepath.Join(repo, target.root, filepath.FromSlash(rel)), want)
				}
			})
		}
	}
}

func TestBundledSkillsExcludedFromMinimalAndSkipTemplates(t *testing.T) {
	for _, target := range bundledSkillTargets() {
		for _, mode := range []string{"minimal", "skip-templates"} {
			t.Run(target.name+"/"+mode, func(t *testing.T) {
				repo := newHarnessRepo(t)
				opts := target.opts
				if mode == "minimal" {
					opts.Profile = ProfileMinimal
				} else {
					opts.SkipTemplates = true
				}
				if _, err := InitRepo(repo, opts); err != nil {
					t.Fatal(err)
				}
				for rel := range templates.BundledSkillFiles() {
					assertBundledAbsent(t, filepath.Join(repo, target.root, filepath.FromSlash(rel)))
				}
			})
		}
	}
}

func TestBundledSkillsReinitIsIdempotent(t *testing.T) {
	for _, target := range bundledSkillTargets() {
		t.Run(target.name, func(t *testing.T) {
			repo := newHarnessRepo(t)
			if _, err := InitRepo(repo, target.opts); err != nil {
				t.Fatal(err)
			}
			assertBundledFile(t, filepath.Join(repo, target.root, "tdd", "SKILL.md"), templates.BundledSkillFiles()["tdd/SKILL.md"])
			before := readTree(t, repo)
			if _, err := InitRepo(repo, target.opts); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, readTree(t, repo)) {
				t.Fatal("reinit changed installed bytes")
			}
		})
	}
}

func TestBundledSkillsConflictFailsBeforeAnyWrites(t *testing.T) {
	for _, target := range bundledSkillTargets() {
		for _, rel := range []string{"tdd/SKILL.md", "tdd/tests.md", "tdd/agents/openai.yaml", "tdd/LICENSE", "tdd/SOURCE.md"} {
			t.Run(target.name+"/"+rel, func(t *testing.T) {
				repo := newHarnessRepo(t)
				writeBundledFixture(t, filepath.Join(repo, target.root, filepath.FromSlash(rel)), "custom content\n")
				before := readTree(t, repo)
				_, err := InitRepo(repo, target.opts)
				if err == nil {
					t.Fatal("expected existing custom bundle path to reject setup")
				}
				if !strings.Contains(err.Error(), filepath.Base(rel)) {
					t.Errorf("conflict error should identify file %s: %v", rel, err)
				}
				if !reflect.DeepEqual(before, readTree(t, repo)) {
					t.Fatal("conflict wrote files before rejection")
				}
			})
		}
	}
}

func TestBundledSkillsRejectSymlinkOutsideRepo(t *testing.T) {
	for _, target := range bundledSkillTargets() {
		for _, rel := range []string{"tdd", "tdd/tests.md", "tdd/agents"} {
			t.Run(target.name+"/"+rel, func(t *testing.T) {
				repo, outside := newHarnessRepo(t), t.TempDir()
				writeBundledFixture(t, filepath.Join(outside, "sentinel"), "outside content\n")
				link := filepath.Join(repo, target.root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, link); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
				outsideBefore := readTree(t, outside)
				if _, err := InitRepo(repo, target.opts); err == nil {
					t.Fatal("expected symlink outside repository to reject setup")
				}
				if !reflect.DeepEqual(outsideBefore, readTree(t, outside)) {
					t.Fatal("setup changed files outside repository")
				}
				assertBundledAbsent(t, filepath.Join(repo, ".compound-agent"))
				assertBundledAbsent(t, filepath.Join(repo, "AGENTS.md"))
			})
		}
	}
}

func TestBundledSkillsMinimalDowngradeRequiresConfirmation(t *testing.T) {
	for _, target := range bundledSkillTargets() {
		t.Run(target.name, func(t *testing.T) {
			repo := newHarnessRepo(t)
			// A bundle alone must trigger the gate; native workflow files are absent.
			path := filepath.Join(repo, target.root, "tdd", "SKILL.md")
			writeBundledFixture(t, path, templates.BundledSkillFiles()["tdd/SKILL.md"])
			before := readTree(t, repo)
			opts := target.opts
			opts.Profile = ProfileMinimal
			_, err := InitRepo(repo, opts)
			if err == nil || !strings.Contains(err.Error(), "confirm-prune") {
				t.Fatalf("expected confirmation error for bundle downgrade, got %v", err)
			}
			if !reflect.DeepEqual(before, readTree(t, repo)) {
				t.Fatal("unconfirmed downgrade changed repository files")
			}
		})
	}
}

func TestBundledSkillsRemovalPreservesCustomFilesAndLessons(t *testing.T) {
	for _, target := range bundledSkillTargets() {
		for _, mode := range []string{"uninstall", "minimal-downgrade"} {
			t.Run(target.name+"/"+mode, func(t *testing.T) {
				repo := newHarnessRepo(t)
				if _, err := InitRepo(repo, target.opts); err != nil {
					t.Fatal(err)
				}
				files := templates.BundledSkillFiles()
				assertBundledFile(t, filepath.Join(repo, target.root, "tdd", "SKILL.md"), files["tdd/SKILL.md"])
				modifiedRel := "tdd/tests.md"
				modified := filepath.Join(repo, target.root, filepath.FromSlash(modifiedRel))
				unrelated := filepath.Join(repo, target.root, "my-skill", "SKILL.md")
				extra := filepath.Join(repo, target.root, "tdd", "user-notes.md")
				lessons := filepath.Join(repo, ".compound-agent", "lessons", "index.jsonl")
				for _, path := range []string{modified, unrelated, extra, lessons} {
					writeBundledFixture(t, path, "user-owned bytes\n")
				}
				if mode == "uninstall" {
					if _, err := Uninstall(repo, UninstallOptions{Mode: UninstallTemplates}); err != nil {
						t.Fatal(err)
					}
				} else {
					opts := target.opts
					opts.Profile, opts.ConfirmPrune = ProfileMinimal, true
					if _, err := InitRepo(repo, opts); err != nil {
						t.Fatal(err)
					}
				}
				for rel := range files {
					if rel != modifiedRel {
						assertBundledAbsent(t, filepath.Join(repo, target.root, filepath.FromSlash(rel)))
					}
				}
				for _, path := range []string{modified, unrelated, extra, lessons} {
					assertBundledFile(t, path, "user-owned bytes\n")
				}
			})
		}
	}
}
