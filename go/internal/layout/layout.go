// Package layout centralizes repository-local compound-agent paths.
package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// CanonicalRoot is the harness-neutral compound-agent data directory.
	CanonicalRoot = ".compound-agent"
	// CanonicalLessonsDir is the durable, git-tracked lessons directory.
	CanonicalLessonsDir = ".compound-agent/lessons"
	// CanonicalLessonsPath is the canonical lessons JSONL path.
	CanonicalLessonsPath = ".compound-agent/lessons/index.jsonl"
	// CanonicalCacheDir is the rebuildable cache and runtime directory.
	CanonicalCacheDir = ".compound-agent/.cache"
	// LegacyLessonsDir is the pre-neutral-layout lessons directory.
	LegacyLessonsDir = ".claude/lessons"
	// LegacyLessonsPath is the pre-neutral-layout lessons JSONL path.
	LegacyLessonsPath = ".claude/lessons/index.jsonl"
)

// ResolveLessonsPath returns the absolute path of the repository's single
// lessons store. Existing legacy repositories keep using their legacy store
// until setup migrates it. A repository containing both directories is
// ambiguous and fails closed so callers cannot split reads and writes.
func ResolveLessonsPath(repoRoot string) (string, error) {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", fmt.Errorf("resolve repository root %q: %w", repoRoot, err)
	}

	canonicalDir := filepath.Join(absRoot, filepath.FromSlash(CanonicalLessonsDir))
	legacyDir := filepath.Join(absRoot, filepath.FromSlash(LegacyLessonsDir))
	canonicalExists, err := SafePathExists(absRoot, canonicalDir)
	if err != nil {
		return "", fmt.Errorf("inspect canonical lessons directory %s: %w", canonicalDir, err)
	}
	legacyExists, err := SafePathExists(absRoot, legacyDir)
	if err != nil {
		return "", fmt.Errorf("inspect legacy lessons directory %s: %w", legacyDir, err)
	}
	if canonicalExists && legacyExists {
		return "", fmt.Errorf("conflicting lessons directories: both %s and %s exist", canonicalDir, legacyDir)
	}
	selectedDir := canonicalDir
	if legacyExists {
		selectedDir = legacyDir
	}
	indexPath := filepath.Join(selectedDir, "index.jsonl")
	if _, err := SafePathExists(absRoot, indexPath); err != nil {
		return "", fmt.Errorf("inspect lessons index %s: %w", indexPath, err)
	}
	return indexPath, nil
}

// ResolveLessonsFile returns a safe path for a file in the active lessons
// directory. It rejects nested names and symbolic links in any existing path
// component so callers cannot read or write outside the repository.
func ResolveLessonsFile(repoRoot, name string) (string, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return "", fmt.Errorf("invalid lessons file name %q", name)
	}
	lessonsPath, err := ResolveLessonsPath(repoRoot)
	if err != nil {
		return "", err
	}
	filePath := filepath.Join(filepath.Dir(lessonsPath), name)
	if _, err := SafePathExists(repoRoot, filePath); err != nil {
		return "", fmt.Errorf("inspect lessons file %s: %w", filePath, err)
	}
	return filePath, nil
}

// ResolveCachePath returns a safe absolute path inside the repository's
// rebuildable cache directory. Existing symbolic-link components are rejected.
func ResolveCachePath(repoRoot string, elements ...string) (string, error) {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", fmt.Errorf("resolve repository root %q: %w", repoRoot, err)
	}
	parts := []string{absRoot, filepath.FromSlash(CanonicalCacheDir)}
	for _, element := range elements {
		if element == "" || filepath.IsAbs(element) || filepath.Base(element) != element ||
			element == "." || element == ".." {
			return "", fmt.Errorf("invalid cache path element %q", element)
		}
		parts = append(parts, element)
	}
	path := filepath.Join(parts...)
	if _, err := SafePathExists(absRoot, path); err != nil {
		return "", fmt.Errorf("inspect cache path %s: %w", path, err)
	}
	return path, nil
}

// SafePathExists reports whether path exists beneath repoRoot without
// traversing symbolic links. Missing final components are allowed, but every
// existing component below the repository root is inspected first.
//
//nolint:cyclop // Each branch is a distinct fail-closed filesystem condition.
func SafePathExists(repoRoot, path string) (bool, error) {
	absRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return false, fmt.Errorf("resolve repository root: %w", err)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false, fmt.Errorf("resolve path: %w", err)
	}
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		return false, fmt.Errorf("compare path to repository root: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false, fmt.Errorf("path is outside repository root: %s", path)
	}
	if rel == "." {
		return true, nil
	}

	current := absRoot
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("symbolic link is not allowed: %s", current)
		}
	}
	return true, nil
}
