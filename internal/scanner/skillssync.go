package scanner

import (
	"fmt"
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
	Action  string `json:"action"` // link, relink, backup-link, unlink, ok, conflict, invalid
	Message string `json:"message,omitempty"`
}

// SyncSkillsOptions controls canonical skills linking.
type SyncSkillsOptions struct {
	DryRun     bool
	Project    bool
	Tools      []string // explicit client names; empty = installed clients
	Force      bool     // allow replacing symlinks and backing up real directories
	OnlySkills []string // optional stack selection; empty = all canonical skills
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

func replaceSymlink(source, linkPath string) error {
	if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(linkPath), fmt.Sprintf(".%s.tk-%d", filepath.Base(linkPath), os.Getpid()))
	_ = os.Remove(tmp)
	if err := os.Symlink(source, tmp); err != nil {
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
				if opts.Force {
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
			if serr != nil || fi.Mode()&os.ModeSymlink == 0 {
				continue
			}
			if target, inside := linkPointsInside(full, root); inside {
				changes = append(changes, SkillLinkChange{
					Tool: tgt.Tool, Skill: name, Link: full, Target: target,
					Action: "unlink", Message: "canonical skill no longer exists",
				})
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
		case "link", "relink", "backup-link", "unlink":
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
	for _, c := range changes {
		switch c.Action {
		case "link":
			if err := replaceSymlink(c.Target, c.Link); err != nil {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("link %s: %w", c.Link, err)
			}
			applied++
		case "relink":
			if err := replaceSymlink(c.Target, c.Link); err != nil {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("relink %s: %w", c.Link, err)
			}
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
			if err := replaceSymlink(c.Target, c.Link); err != nil {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("link %s: %w", c.Link, err)
			}
			applied++
		case "unlink":
			if err := os.Remove(c.Link); err != nil && !os.IsNotExist(err) {
				_ = s.AbortSkillSnapshot(snap)
				return changes, fmt.Errorf("unlink %s: %w", c.Link, err)
			}
			applied++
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
