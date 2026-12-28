package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// SkillLinkChange describes one link operation from a canonical skills source
// into a client skill directory.
type SkillLinkChange struct {
	Tool    string `json:"tool"`
	Skill   string `json:"skill"`
	Link    string `json:"link"`
	Target  string `json:"target,omitempty"`
	Action  string `json:"action"` // link, relink, backup-link, copy, recopy, unlink, ok, conflict, invalid
	Message string `json:"message,omitempty"`
}

// SyncSkillsOptions controls canonical skills linking.
type SyncSkillsOptions struct {
	DryRun     bool
	Project    bool
	Tools      []string // explicit client names; empty = installed clients
	Force      bool     // allow replacing symlinks and backing up real directories
	OnlySkills []string // optional stack selection; empty = all canonical skills
	NoPrune    bool     // with OnlySkills: leave unselected links alone
}

// CanonicalSkillsDir returns the canonical skills source root for global or
// project scope. Global lives under ~/.toolkitbox; project under <repo>/.toolkitbox.
func (s *Scanner) CanonicalSkillsDir(project bool) string {
	if project && s.projectRoot != "" {
		return filepath.Join(s.projectRoot, ".toolkitbox", "skills")
	}
	return filepath.Join(config.ToolkitDir(s.home), "skills")
}

// LastSkillSyncChanges returns the changes from the most recent skills sync.
func (s *Scanner) LastSkillSyncChanges() []SkillLinkChange {
	return append([]SkillLinkChange(nil), s.skillChanges...)
}

type skillTarget struct {
	Tool string
	Dir  string
}

func (s *Scanner) skillSyncTargets(opts SyncSkillsOptions) ([]skillTarget, error) {
	explicit := map[string]bool{}
	for _, t := range opts.Tools {
		explicit[strings.TrimSpace(t)] = true
	}
	known := map[string]bool{}
	for _, def := range config.ToolDefinitions {
		known[def.Name] = true
	}
	for t := range explicit {
		if t != "" && !known[t] {
			return nil, fmt.Errorf("unknown tool %q", t)
		}
	}
	seen := map[string]bool{}
	var out []skillTarget
	for _, def := range config.ToolDefinitions {
		if len(explicit) > 0 {
			if !explicit[def.Name] {
				continue
			}
		} else if !def.IsInstalled(s.home) {
			continue
		}
		var dir string
		if opts.Project {
			if s.projectRoot == "" {
				return nil, fmt.Errorf("no project root detected (run inside a git repository)")
			}
			if len(def.ProjectSkillsDirs) == 0 {
				continue
			}
			shared := filepath.Join(s.projectRoot, ".agents", "skills")
			for _, rel := range def.ProjectSkillsDirs {
				cand := filepath.Join(s.projectRoot, filepath.FromSlash(strings.TrimSuffix(rel, "/")))
				if filepath.Clean(cand) == shared {
					dir = shared
					break
				}
			}
			if dir == "" {
				rel := strings.TrimSuffix(def.ProjectSkillsDirs[0], "/")
				dir = filepath.Join(s.projectRoot, filepath.FromSlash(rel))
			}
		} else {
			paths := def.GetSkillsPaths(s.home)
			if len(paths) == 0 {
				continue
			}
			// Prefer the cross-agent ~/.agents/skills fabric when the tool
			// documents reading it, so one shared link covers many clients.
			shared := filepath.Join(s.home, ".agents", "skills")
			for _, p := range paths {
				if filepath.Clean(p) == shared {
					dir = shared
					break
				}
			}
			if dir == "" {
				dir = paths[0]
			}
		}
		dir = filepath.Clean(dir)
		if dir == "" || dir == "." || seen[dir] {
			continue
		}
		seen[dir] = true
		out = append(out, skillTarget{Tool: def.Name, Dir: dir})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tool != out[j].Tool {
			return out[i].Tool < out[j].Tool
		}
		return out[i].Dir < out[j].Dir
	})
	return out, nil
}

func canonicalSkillEntries(root string) (map[string]string, []string) {
	valid := map[string]string{}
	var invalid []string
	entries, err := os.ReadDir(root)
	if err != nil {
		return valid, invalid
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(root, name)
		fi, statErr := os.Stat(path)
		if statErr != nil || !fi.IsDir() {
			continue
		}
		if fileExists(filepath.Join(path, skillFileOn)) {
			valid[name] = path
		} else {
			invalid = append(invalid, name)
		}
	}
	sort.Strings(invalid)
	return valid, invalid
}

func linkPointsInside(linkPath, root string) (string, bool) {
	raw, err := os.Readlink(linkPath)
	if err != nil {
		return "", false
	}
	target := raw
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(linkPath), target)
	}
	target = filepath.Clean(target)
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return target, false
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return target, false
	}
	return target, true
}

func sameLinkTarget(linkPath, source string) bool {
	raw, err := os.Readlink(linkPath)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(filepath.Dir(linkPath), raw)
	}
	return filepath.Clean(raw) == filepath.Clean(source)
}

// symlinkFn is overridden in tests to exercise the managed-copy fallback used
// on Windows or terminals where symlink creation is not permitted.
var symlinkFn = os.Symlink

type skillCopyState struct {
	Copies map[string]string `json:"copies"` // link path -> canonical skill source
}

func (s *Scanner) skillCopyStatePath() string {
	return filepath.Join(config.ToolkitDir(s.home), "skill-copies.json")
}

func (s *Scanner) loadSkillCopies() map[string]string {
	out := map[string]string{}
	raw, err := os.ReadFile(s.skillCopyStatePath())
	if err != nil {
		return out
	}
	var st skillCopyState
	if json.Unmarshal(raw, &st) == nil && st.Copies != nil {
		for k, v := range st.Copies {
			out[filepath.Clean(k)] = filepath.Clean(v)
		}
	}
	return out
}

func (s *Scanner) saveSkillCopies(copies map[string]string) error {
	dir := config.ToolkitDir(s.home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(skillCopyState{Copies: copies}, "", "  ")
	if err != nil {
		return err
	}
	path := s.skillCopyStatePath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func sameCleanPath(a, b string) bool {
	return a != "" && b != "" && filepath.Clean(a) == filepath.Clean(b)
}

func pathInsideRoot(path, root string) (string, bool) {
	path = filepath.Clean(path)
	rel, err := filepath.Rel(filepath.Clean(root), path)
	if err != nil {
		return path, false
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return path, false
	}
	return path, true
}

func treeDigest(root string) (string, error) {
	h := sha256.New()
	var paths []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)
	for _, rel := range paths {
		full := filepath.Join(root, filepath.FromSlash(rel))
		fi, err := os.Lstat(full)
		if err != nil {
			return "", err
		}
		_, _ = io.WriteString(h, rel+"\x00")
		if fi.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(full)
			if err != nil {
				return "", err
			}
			_, _ = io.WriteString(h, "L"+target)
			continue
		}
		if fi.IsDir() {
			_, _ = io.WriteString(h, "D")
			continue
		}
		f, err := os.Open(full)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(h, f)
		_ = f.Close()
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func treesEqual(a, b string) (bool, error) {
	da, err := treeDigest(a)
	if err != nil {
		return false, err
	}
	db, err := treeDigest(b)
	if err != nil {
		return false, err
	}
	return da == db, nil
}

// replaceManagedCopy copies the canonical skill directory into linkPath. It is
// the fallback when creating a symlink is not permitted (common on Windows).
func replaceManagedCopy(source, linkPath string) error {
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(linkPath), fmt.Sprintf(".%s.tk-copy-%d", filepath.Base(linkPath), os.Getpid()))
	_ = os.RemoveAll(tmp)
	if err := copyTree(source, tmp); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if fi, err := os.Lstat(linkPath); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
			if err := os.Remove(linkPath); err != nil {
				_ = os.RemoveAll(tmp)
				return err
			}
		} else if err := os.RemoveAll(linkPath); err != nil {
			_ = os.RemoveAll(tmp)
			return err
		}
	}
	if err := os.Rename(tmp, linkPath); err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	return nil
}

func linkSkillEntry(source, linkPath string, copies map[string]string) (bool, error) {
	if err := replaceSymlink(source, linkPath); err == nil {
		delete(copies, filepath.Clean(linkPath))
		return false, nil
	} else {
		if copyErr := replaceManagedCopy(source, linkPath); copyErr != nil {
			return false, fmt.Errorf("symlink failed (%v); managed copy failed: %w", err, copyErr)
		}
		copies[filepath.Clean(linkPath)] = filepath.Clean(source)
		return true, nil
	}
}

func replaceSymlink(source, linkPath string) error {
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(linkPath), fmt.Sprintf(".%s.tk-%d", filepath.Base(linkPath), os.Getpid()))
	_ = os.Remove(tmp)
	if err := symlinkFn(source, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, linkPath); err != nil {
		// Windows cannot rename over an existing link; remove then retry. Never
		// remove a real directory that raced into the target path.
		if fi, lerr := os.Lstat(linkPath); lerr == nil && fi.IsDir() && fi.Mode()&os.ModeSymlink == 0 {
			_ = os.Remove(tmp)
			return fmt.Errorf("target became a directory; refusing to replace")
		}
		_ = os.Remove(linkPath)
		if err2 := os.Rename(tmp, linkPath); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

func skillBackupPath(base, tool, name string) string {
	return filepath.Join(base, tool, name)
}

// SyncCanonicalSkills links each <source>/<skill>/SKILL.md directory into the
// selected clients' skill directories. Existing real directories are conflicts
// unless Force is set, in which case they are moved into ~/.toolkitbox/skill-backups
// before the link is created. Stale links pointing into the canonical root are
// removed. Every mutating run snapshots skill roots first and is undoable as a
// single history step.
func (s *Scanner) SyncCanonicalSkills(opts SyncSkillsOptions) ([]SkillLinkChange, error) {
	if opts.Project && s.projectRoot == "" {
		return nil, fmt.Errorf("no project root detected (run inside a git repository)")
	}
	root := filepath.Clean(s.CanonicalSkillsDir(opts.Project))
	fullSync := len(opts.OnlySkills) == 0
	valid, invalid := canonicalSkillEntries(root)
	if len(opts.OnlySkills) > 0 {
		want := map[string]bool{}
		for _, n := range opts.OnlySkills {
			want[n] = true
		}
		kept := map[string]string{}
		var missing []string
		for n, src := range valid {
			if want[n] {
				kept[n] = src
			}
		}
		for n := range want {
			if _, ok := valid[n]; !ok {
				missing = append(missing, n)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			return nil, fmt.Errorf("profile references unknown canonical skill(s): %s", strings.Join(missing, ", "))
		}
		valid = kept
		invalid = nil
	}
	if len(valid) == 0 && len(invalid) == 0 {
		return nil, fmt.Errorf("no canonical skills found in %s (create <name>/SKILL.md there first)", root)
	}
	targets, err := s.skillSyncTargets(opts)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(valid))
	for name := range valid {
		names = append(names, name)
	}
	sort.Strings(names)
	backupBase := filepath.Join(config.ToolkitDir(s.home), "skill-backups", time.Now().Format("20060102-150405"))
	copies := s.loadSkillCopies()
	copiesDirty := false

	var changes []SkillLinkChange
	for _, name := range invalid {
		changes = append(changes, SkillLinkChange{
			Skill:   name,
			Link:    filepath.Join(root, name),
			Action:  "invalid",
			Message: "missing SKILL.md",
		})
	}
	for _, tgt := range targets {
		for _, name := range names {
			source := valid[name]
			link := filepath.Join(tgt.Dir, name)
			ch := SkillLinkChange{Tool: tgt.Tool, Skill: name, Link: link, Target: source}
			fi, lerr := os.Lstat(link)
			switch {
			case os.IsNotExist(lerr):
				ch.Action = "link"
			case lerr != nil:
				ch.Action = "conflict"
				ch.Message = lerr.Error()
			case fi.Mode()&os.ModeSymlink != 0:
				if sameLinkTarget(link, source) {
					ch.Action = "ok"
				} else if opts.Force {
					ch.Action = "relink"
					ch.Message = "replacing existing symlink"
				} else {
					ch.Action = "conflict"
					ch.Message = "symlink already exists and points elsewhere (use --force to replace)"
				}
			default:
				cleaned := filepath.Clean(link)
				if fi.IsDir() && sameCleanPath(copies[cleaned], source) {
					if equal, err := treesEqual(source, link); err == nil && equal {
						ch.Action = "ok"
						ch.Message = "managed copy up to date"
					} else {
						ch.Action = "recopy"
						ch.Message = "updating managed copy from canonical source"
					}
				} else if opts.Force {
					ch.Action = "backup-link"
					ch.Message = "existing path moved to " + skillBackupPath(backupBase, tgt.Tool, name)
				} else {
					ch.Action = "conflict"
					ch.Message = "real directory or file exists (use --force to back it up and replace)"
				}
			}
			changes = append(changes, ch)
		}
		// Prune stale links into the canonical source that no longer name a
		// canonical skill. Symlinks outside the canonical root are left alone.
		if opts.NoPrune {
			continue
		}
		entries, rerr := os.ReadDir(tgt.Dir)
		if rerr != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if _, ok := valid[name]; ok {
				continue
			}
			full := filepath.Join(tgt.Dir, name)
			fi, serr := os.Lstat(full)
			if serr != nil {
				continue
			}
			if fi.Mode()&os.ModeSymlink != 0 {
				if target, inside := linkPointsInside(full, root); inside {
					changes = append(changes, SkillLinkChange{
						Tool: tgt.Tool, Skill: name, Link: full, Target: target,
						Action: "unlink", Message: "canonical skill no longer exists",
					})
				}
				continue
			}
			if fi.IsDir() {
				if target, ok := copies[filepath.Clean(full)]; ok {
					if _, inside := pathInsideRoot(target, root); inside {
						changes = append(changes, SkillLinkChange{
							Tool: tgt.Tool, Skill: name, Link: full, Target: target,
							Action: "unlink", Message: "canonical skill no longer exists (managed copy)",
						})
					}
				}
			}
		}
	}
	s.skillChanges = append([]SkillLinkChange(nil), changes...)
	if opts.DryRun {
		s.bumpRev()
		return changes, nil
	}

	var mutations int
	for _, c := range changes {
		switch c.Action {
		case "link", "relink", "backup-link", "copy", "recopy", "unlink":
			mutations++
		}
	}
	if mutations == 0 {
		_ = s.updateSkillLock(opts.Project, valid, fullSync)
		s.bumpRev()
		return changes, nil
	}
	snap, err := s.BeginSkillSnapshot()
	if err != nil {
		return changes, fmt.Errorf("snapshot skills: %w", err)
	}
	applied := 0
	for i := range changes {
		c := &changes[i]
		switch c.Action {
		case "link", "relink":
			usedCopy, err := linkSkillEntry(c.Target, c.Link, copies)
			if err != nil {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("link %s: %w", c.Link, err)
			}
			if usedCopy {
				c.Action = "copy"
				c.Message = "symlink unavailable; using managed copy"
				copiesDirty = true
			} else if copies != nil {
				// Entry may have been removed when a symlink succeeded.
				copiesDirty = true
			}
			applied++
		case "recopy":
			if err := replaceManagedCopy(c.Target, c.Link); err != nil {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("recopy %s: %w", c.Link, err)
			}
			copies[filepath.Clean(c.Link)] = filepath.Clean(c.Target)
			copiesDirty = true
			applied++
		case "backup-link":
			backup := skillBackupPath(backupBase, c.Tool, c.Skill)
			if err := os.MkdirAll(filepath.Dir(backup), 0o700); err != nil {
				_ = s.AbortSkillSnapshot(snap)
				return changes, err
			}
			if err := os.Rename(c.Link, backup); err != nil {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("backup %s: %w", c.Link, err)
			}
			usedCopy, err := linkSkillEntry(c.Target, c.Link, copies)
			if err != nil {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("link %s: %w", c.Link, err)
			}
			if usedCopy {
				c.Action = "copy"
				c.Message = "backed up existing path; symlink unavailable, using managed copy"
			}
			copiesDirty = true
			applied++
		case "unlink":
			cleaned := filepath.Clean(c.Link)
			if _, managed := copies[cleaned]; managed {
				if err := os.RemoveAll(c.Link); err != nil && !os.IsNotExist(err) {
					_ = s.AbortSkillSnapshot(snap)
					return changes, fmt.Errorf("unlink managed copy %s: %w", c.Link, err)
				}
				delete(copies, cleaned)
				copiesDirty = true
			} else if err := os.Remove(c.Link); err != nil && !os.IsNotExist(err) {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("unlink %s: %w", c.Link, err)
			}
			applied++
		}
	}
	if copiesDirty {
		if err := s.saveSkillCopies(copies); err != nil {
			_ = s.AbortSkillSnapshot(snap)
			return changes, fmt.Errorf("save managed skill copies: %w", err)
		}
	}
	scope := "global"
	if opts.Project {
		scope = "project"
	}
	desc := fmt.Sprintf("Sync %d canonical skill link(s) (%s)", applied, scope)
	if applied == 1 {
		desc = fmt.Sprintf("Sync 1 canonical skill link (%s)", scope)
	}
	s.CommitSkillSnapshot(snap, desc)
	_ = s.updateSkillLock(opts.Project, valid, fullSync)
	return changes, nil
}
