package scanner

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// InstallCanonicalSkill writes a bundled or explicit skill into the canonical
// skills source. Existing content is only replaced when force is true, and
// the operation is snapshotted so undo/restore includes the canonical file.
func (s *Scanner) InstallCanonicalSkill(name, content string, force bool) (string, bool, error) {
	safe := strings.TrimSpace(name)
	if safe == "" || strings.ContainsAny(safe, `/\`) || safe == "." || safe == ".." || strings.HasPrefix(safe, ".") {
		return "", false, fmt.Errorf("invalid skill name %q", name)
	}
	if strings.TrimSpace(content) == "" {
		return "", false, errors.New("refusing to write empty skill content")
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	root := s.CanonicalSkillsDir(false)
	dir := filepath.Join(root, safe)
	file := filepath.Join(dir, skillFileOn)
	if raw, err := os.ReadFile(file); err == nil {
		if string(raw) == content {
			return dir, false, nil
		}
		if !force {
			return dir, false, fmt.Errorf("canonical skill %q already exists at %s (pass --force to replace)", safe, dir)
		}
	}
	snap, err := s.BeginSkillSnapshot()
	if err != nil {
		return dir, false, fmt.Errorf("snapshot skills: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		_ = s.AbortSkillSnapshot(snap)
		return dir, false, err
	}
	tmp := file + ".tk-install"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		_ = s.AbortSkillSnapshot(snap)
		return dir, false, err
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp)
		_ = s.AbortSkillSnapshot(snap)
		return dir, false, err
	}
	s.CommitSkillSnapshot(snap, "Install canonical skill "+safe)
	return dir, true, nil
}

// PreviewSkillSyncChanges computes link/conflict actions for one skill
// without writing files, including when the canonical skill is not installed
// yet. Callers use it for conflict previews before installing bundled skills.
func (s *Scanner) PreviewSkillSyncChanges(name string, opts SyncSkillsOptions) ([]SkillLinkChange, error) {
	if opts.Project && s.projectRoot == "" {
		return nil, fmt.Errorf("no project root detected (run inside a git repository)")
	}
	targets, err := s.skillSyncTargets(opts)
	if err != nil {
		return nil, err
	}
	source := filepath.Join(s.CanonicalSkillsDir(opts.Project), name)
	copies := s.loadSkillCopies()
	backupBase := filepath.Join(config.ToolkitDir(s.home), "skill-backups", "(preview)")
	var changes []SkillLinkChange
	for _, tgt := range targets {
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
	return changes, nil
}
