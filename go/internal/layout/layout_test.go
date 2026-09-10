package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveLessonsPath_DefaultsToCanonicalNeutralStore(t *testing.T) {
	repoRoot := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	relativeRoot, err := filepath.Rel(cwd, repoRoot)
	if err != nil {
		t.Fatalf("make repo root relative: %v", err)
	}

	got, err := ResolveLessonsPath(relativeRoot)
	if err != nil {
		t.Fatalf("ResolveLessonsPath: %v", err)
	}

	want := filepath.Join(repoRoot, ".compound-agent", "lessons", "index.jsonl")
	if got != want {
		t.Errorf("ResolveLessonsPath = %q, want canonical path %q", got, want)
	}
	if !filepath.IsAbs(got) {
		t.Errorf("ResolveLessonsPath returned non-absolute path %q", got)
	}
}

func TestResolveLessonsPath_UsesLegacyStoreWhenNeutralStoreIsAbsent(t *testing.T) {
	repoRoot := t.TempDir()
	legacyPath := filepath.Join(repoRoot, ".claude", "lessons", "index.jsonl")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatalf("mkdir legacy lessons: %v", err)
	}
	if err := os.WriteFile(legacyPath, []byte("legacy\n"), 0o644); err != nil {
		t.Fatalf("seed legacy lessons: %v", err)
	}

	got, err := ResolveLessonsPath(repoRoot)
	if err != nil {
		t.Fatalf("ResolveLessonsPath: %v", err)
	}
	if got != legacyPath {
		t.Errorf("ResolveLessonsPath = %q, want existing legacy path %q", got, legacyPath)
	}
}

func TestResolveLessonsPath_RejectsSymlinkedLessonsDirectory(t *testing.T) {
	repoRoot := t.TempDir()
	externalDir := t.TempDir()
	lessonsDir := filepath.Join(repoRoot, ".compound-agent", "lessons")
	if err := os.MkdirAll(filepath.Dir(lessonsDir), 0o755); err != nil {
		t.Fatalf("mkdir neutral root: %v", err)
	}
	if err := os.Symlink(externalDir, lessonsDir); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := ResolveLessonsPath(repoRoot)
	if err == nil {
		t.Fatal("ResolveLessonsPath must reject a symlinked lessons directory")
	}
	if !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("error should identify symbolic link, got: %v", err)
	}
}

func TestResolveLessonsPath_RejectsSymlinkedStorageAncestor(t *testing.T) {
	repoRoot := t.TempDir()
	externalDir := t.TempDir()
	if err := os.Symlink(externalDir, filepath.Join(repoRoot, ".compound-agent")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := ResolveLessonsPath(repoRoot)
	if err == nil {
		t.Fatal("ResolveLessonsPath must reject a symlinked storage ancestor")
	}
	if !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("error should identify symbolic link, got: %v", err)
	}
}

func TestResolveLessonsPath_RejectsSymlinkedLessonsIndex(t *testing.T) {
	repoRoot := t.TempDir()
	lessonsDir := filepath.Join(repoRoot, ".compound-agent", "lessons")
	if err := os.MkdirAll(lessonsDir, 0o755); err != nil {
		t.Fatalf("mkdir lessons: %v", err)
	}
	externalPath := filepath.Join(t.TempDir(), "outside.jsonl")
	if err := os.WriteFile(externalPath, []byte("outside\n"), 0o644); err != nil {
		t.Fatalf("write external index: %v", err)
	}
	if err := os.Symlink(externalPath, filepath.Join(lessonsDir, "index.jsonl")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := ResolveLessonsPath(repoRoot)
	if err == nil {
		t.Fatal("ResolveLessonsPath must reject a symlinked lessons index")
	}
	if !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("error should identify symbolic link, got: %v", err)
	}
}
