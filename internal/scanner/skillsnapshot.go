package scanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
)

type skillSnapshotManifest struct {
	Roots []string `json:"roots"`
}

// SkillRoots lists every skill directory toolkitbox knows about (global
// and project) for snapshotting external `npx skills` operations.
func (s *Scanner) SkillRoots() []string {
	seen := map[string]bool{}
	var roots []string
	add := func(p string) {
		p = filepath.Clean(p)
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		roots = append(roots, p)
	}
	// Canonical skill sources are included so installing or editing them is
	// covered by the same snapshot/undo flow as client links.
	add(filepath.Join(config.ToolkitDir(s.home), "skills"))
	if s.projectRoot != "" {
		add(filepath.Join(s.projectRoot, ".toolkitbox", "skills"))
	}
	for _, def := range config.ToolDefinitions {
		for _, rel := range def.SkillsPaths {
			add(config.ExpandPath(s.home, rel))
		}
		if s.projectRoot != "" {
			for _, rel := range def.ProjectSkillsDirs {
				add(filepath.Join(s.projectRoot, filepath.FromSlash(strings.TrimSuffix(rel, "/"))))
			}
		}
	}
	sort.Strings(roots)
	return roots
}

// BeginSkillSnapshot captures all current skill directories so a
// subsequent external skills CLI run can be undone or rolled back.
func (s *Scanner) BeginSkillSnapshot() (string, error) {
	return s.snapshotSkillRoots(s.SkillRoots())
}

func (s *Scanner) snapshotSkillRoots(roots []string) (string, error) {
	base := filepath.Join(config.ToolkitDir(s.home), "skill-snapshots")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	_ = os.Chmod(base, 0o700)
	dir, err := os.MkdirTemp(base, time.Now().Format("20060102-150405")+"-*")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	for i, root := range roots {
		if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
			continue
		}
		if err := copyTree(root, filepath.Join(dir, "root-"+itoaSnapshot(i))); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
	}
	man, _ := json.Marshal(skillSnapshotManifest{Roots: roots})
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), man, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	s.pruneSkillSnapshots(base, dir)
	return dir, nil
}

func mustManifestRoots(dir string) []string {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil
	}
	var m skillSnapshotManifest
	_ = json.Unmarshal(raw, &m)
	return m.Roots
}

func itoaSnapshot(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func copyTree(src, dst string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		return os.Symlink(target, dst)
	}
	if !fi.IsDir() {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		return os.WriteFile(dst, data, fi.Mode().Perm())
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func (s *Scanner) restoreSkillSnapshot(dir string) error {
	roots := mustManifestRoots(dir)
	if len(roots) == 0 {
		return nil
	}
	for i, root := range roots {
		if err := os.RemoveAll(root); err != nil {
			return err
		}
		backup := filepath.Join(dir, "root-"+itoaSnapshot(i))
		if _, err := os.Stat(backup); err == nil {
			if err := copyTree(backup, root); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Scanner) pruneSkillSnapshots(base, keepDir string) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	sort.Strings(dirs)
	const keep = 20
	if len(dirs) <= keep {
		return
	}
	for _, name := range dirs[:len(dirs)-keep] {
		if filepath.Join(base, name) == keepDir {
			continue
		}
		_ = os.RemoveAll(filepath.Join(base, name))
	}
}

// CommitSkillSnapshot records a completed external skill operation as one
// undoable history entry (undo restores the pre-operation snapshot).
func (s *Scanner) CommitSkillSnapshot(snapDir, desc string) {
	if snapDir == "" {
		return
	}
	roots := mustManifestRoots(snapDir)
	s.recordOp(undoOp{kind: opSkillSnapshot, desc: desc, snapDir: snapDir, snapRoots: roots})
	s.bumpRev()
}

// AbortSkillSnapshot restores the pre-operation snapshot and drops it.
func (s *Scanner) AbortSkillSnapshot(snapDir string) error {
	if snapDir == "" {
		return nil
	}
	err := s.restoreSkillSnapshot(snapDir)
	_ = os.RemoveAll(snapDir)
	s.bumpRev()
	return err
}

func (s *Scanner) undoSkillSnapshotOp(op undoOp) (undoOp, error) {
	roots := op.snapRoots
	if len(roots) == 0 {
		roots = mustManifestRoots(op.snapDir)
	}
	// Capture the current (post-operation) tree for redo.
	postDir, err := s.snapshotSkillRoots(roots)
	if err != nil {
		return undoOp{}, err
	}
	if err := s.restoreSkillSnapshot(op.snapDir); err != nil {
		_ = os.RemoveAll(postDir)
		return undoOp{}, err
	}
	return undoOp{kind: opSkillSnapshot, desc: op.desc, snapDir: postDir, snapRoots: roots}, nil
}
