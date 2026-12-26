package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func setupSkillSyncHome(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	writeTestFile(t, config.FindToolByName("claude").GetMCPServersPath(home), `{"mcpServers":{}}`)
	writeTestFile(t, config.FindToolByName("cursor").GetMCPServersPath(home), `{"mcpServers":{}}`)
	source := filepath.Join(home, ".toolkitbox", "skills", "alpha")
	writeTestFile(t, filepath.Join(source, "SKILL.md"), "---\nname: alpha\ndescription: test skill\n---\n# Alpha\n")
	return home, source
}

func changesByAction(changes []SkillLinkChange, action string) []SkillLinkChange {
	var out []SkillLinkChange
	for _, c := range changes {
		if c.Action == action {
			out = append(out, c)
		}
	}
	return out
}

func TestSyncCanonicalSkillsDryRunApplyScanAndUndo(t *testing.T) {
	home, source := setupSkillSyncHome(t)
	// Pre-existing unrelated skill must survive undo.
	writeTestFile(t, filepath.Join(home, ".claude", "skills", "keep", "SKILL.md"), "---\nname: keep\ndescription: keep me\n---\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	changes, err := sc.SyncCanonicalSkills(SyncSkillsOptions{DryRun: true, Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(changesByAction(changes, "link")); got != 2 {
		t.Fatalf("dry-run links = %d, changes=%+v", got, changes)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Fatalf("dry-run created link: %v", err)
	}

	changes, err = sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(changesByAction(changes, "link")); got != 2 {
		t.Fatalf("apply links = %d, changes=%+v", got, changes)
	}
	for _, dir := range []string{filepath.Join(home, ".claude", "skills", "alpha"), filepath.Join(home, ".agents", "skills", "alpha")} {
		fi, err := os.Lstat(dir)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s should be a symlink: fi=%v err=%v", dir, fi, err)
		}
		if target, _ := os.Readlink(dir); target != source {
			t.Errorf("link %s -> %q, want %q", dir, target, source)
		}
	}
	if sc.HistoryLen() != 1 {
		t.Fatalf("history len = %d", sc.HistoryLen())
	}
	if desc, _ := sc.HistoryTopDesc(); !strings.Contains(desc, "Sync 2 canonical skill link") {
		t.Errorf("history desc = %q", desc)
	}
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	seenAlpha := 0
	for _, sk := range sc.Skills() {
		if sk.Name == "alpha" && sk.Enabled {
			seenAlpha++
		}
	}
	if seenAlpha != 2 {
		t.Errorf("scan should see linked alpha under both tools, got %d", seenAlpha)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Errorf("undo left alpha link: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "keep", "SKILL.md")); err != nil {
		t.Errorf("undo removed unrelated skill: %v", err)
	}
}

func TestSyncCanonicalSkillsConflictsAndForceBackup(t *testing.T) {
	home, source := setupSkillSyncHome(t)
	realDir := filepath.Join(home, ".claude", "skills", "alpha")
	writeTestFile(t, filepath.Join(realDir, "SKILL.md"), "---\nname: alpha\ndescription: hand written\n---\n")
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	changes, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(changesByAction(changes, "conflict")) != 1 || len(changesByAction(changes, "link")) != 1 {
		t.Fatalf("expected one conflict and one link: %+v", changes)
	}
	if fi, err := os.Lstat(realDir); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("conflict modified real dir: fi=%v err=%v", fi, err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".agents", "skills", "alpha")); err != nil {
		t.Errorf("cursor link missing after partial sync: %v", err)
	}

	changes, err = sc.SyncCanonicalSkills(SyncSkillsOptions{Force: true, Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	backed := changesByAction(changes, "backup-link")
	if len(backed) != 1 || !strings.Contains(backed[0].Message, "skill-backups") {
		t.Fatalf("expected backup-link: %+v", changes)
	}
	if target, _ := os.Readlink(realDir); target != source {
		t.Errorf("forced link -> %q, want %q", target, source)
	}
	backup := strings.TrimPrefix(strings.SplitN(backed[0].Message, "skill-backups", 2)[1], "")
	_ = backup
	matches, _ := filepath.Glob(filepath.Join(home, ".toolkitbox", "skill-backups", "*", "claude", "alpha", "SKILL.md"))
	if len(matches) != 1 {
		t.Errorf("backup SKILL.md not found: %v", matches)
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(realDir); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Errorf("undo should restore backed-up real dir: fi=%v err=%v", fi, err)
	}
}

func TestSyncCanonicalSkillsRelinkSymlinkConflict(t *testing.T) {
	home, source := setupSkillSyncHome(t)
	link := filepath.Join(home, ".claude", "skills", "alpha")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/tmp/some-other-skill", link); err != nil {
		t.Fatal(err)
	}
	sc := NewWithHome(home)
	changes, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(changesByAction(changes, "conflict")) != 1 {
		t.Fatalf("symlink conflict missed: %+v", changes)
	}
	if target, _ := os.Readlink(link); target != "/tmp/some-other-skill" {
		t.Errorf("conflict replaced symlink: %q", target)
	}
	changes, err = sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude"}, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(changesByAction(changes, "relink")) != 1 {
		t.Fatalf("expected relink: %+v", changes)
	}
	if target, _ := os.Readlink(link); target != source {
		t.Errorf("relink -> %q, want %q", target, source)
	}
}

func TestSyncCanonicalSkillsPrunesStaleLinksAndReportsInvalid(t *testing.T) {
	home, source := setupSkillSyncHome(t)
	sc := NewWithHome(home)
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(home, ".toolkitbox", "skills", "beta", "SKILL.md"), "---\nname: beta\ndescription: b\n---\n")
	if err := os.MkdirAll(filepath.Join(home, ".toolkitbox", "skills", "broken"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Unrelated user symlink outside the canonical root must not be pruned.
	outside := "/tmp/user-owned-skill"
	if err := os.Symlink(outside, filepath.Join(home, ".claude", "skills", "userlink")); err != nil {
		t.Fatal(err)
	}
	changes, err := sc.SyncCanonicalSkills(SyncSkillsOptions{DryRun: true, Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(changesByAction(changes, "invalid")) != 1 {
		t.Errorf("broken canonical dir should be invalid: %+v", changes)
	}
	if len(changesByAction(changes, "unlink")) != 2 || len(changesByAction(changes, "link")) != 2 {
		t.Fatalf("expected 2 unlink + 2 link: %+v", changes)
	}
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Errorf("stale alpha link should be removed: %v", err)
	}
	if target, _ := os.Readlink(filepath.Join(home, ".agents", "skills", "beta")); !strings.HasSuffix(target, "beta") {
		t.Errorf("beta link wrong: %q", target)
	}
	if target, _ := os.Readlink(filepath.Join(home, ".claude", "skills", "userlink")); target != outside {
		t.Errorf("user symlink was touched: %q", target)
	}
}

func TestSyncCanonicalSkillsProjectScope(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, ".toolkitbox", "skills", "proj", "SKILL.md"), "---\nname: proj\ndescription: p\n---\n")
	sc := NewWithHome(home)
	sc.SetProjectRoot(root)
	changes, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Project: true, Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(changesByAction(changes, "link")) != 2 {
		t.Fatalf("project links = %+v", changes)
	}
	for _, p := range []string{
		filepath.Join(root, ".claude", "skills", "proj"),
		filepath.Join(root, ".agents", "skills", "proj"),
	} {
		if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s not linked: fi=%v err=%v", p, fi, err)
		}
	}
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".claude", "skills", "proj")); !os.IsNotExist(err) {
		t.Errorf("undo left project link: %v", err)
	}
}

func TestSyncCanonicalSkillsErrors(t *testing.T) {
	home := t.TempDir()
	sc := NewWithHome(home)
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}}); err == nil || !strings.Contains(err.Error(), "no canonical skills found") {
		t.Errorf("missing source error = %v", err)
	}
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Project: true}); err == nil || !strings.Contains(err.Error(), "no project root") {
		t.Errorf("project without root error = %v", err)
	}
	writeTestFile(t, filepath.Join(home, ".toolkitbox", "skills", "alpha", "SKILL.md"), "---\nname: alpha\ndescription: a\n---\n")
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"nope"}}); err == nil || !strings.Contains(err.Error(), "unknown tool") {
		t.Errorf("unknown tool error = %v", err)
	}
}

func TestSyncCanonicalSkillsPrefersSharedAgentsDir(t *testing.T) {
	home, _ := setupSkillSyncHome(t)
	// cursor + openhands both document ~/.agents/skills; one shared link should cover both.
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	changes, err := sc.SyncCanonicalSkills(SyncSkillsOptions{DryRun: true, Tools: []string{"cursor", "openhands"}})
	if err != nil {
		t.Fatal(err)
	}
	links := changesByAction(changes, "link")
	if len(links) != 1 || !strings.Contains(links[0].Link, filepath.Join(".agents", "skills", "alpha")) {
		t.Fatalf("expected one shared .agents/skills link, got %+v", links)
	}
}
