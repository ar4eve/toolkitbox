package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallCanonicalSkillSnapshotUndoAndConflict(t *testing.T) {
	home := t.TempDir()
	sc := NewWithHome(home)
	dir, changed, err := sc.InstallCanonicalSkill("demo", "---\nname: demo\n---\nhello\n", false)
	if err != nil || !changed {
		t.Fatalf("install: %v changed=%v", err, changed)
	}
	file := filepath.Join(dir, "SKILL.md")
	if raw, err := os.ReadFile(file); err != nil || !strings.Contains(string(raw), "hello") {
		t.Fatalf("installed file: %v %q", err, raw)
	}
	if _, _, err := sc.InstallCanonicalSkill("demo", "---\nname: demo\n---\nchanged\n", false); err == nil {
		t.Fatal("expected conflict without force")
	}
	if _, changed, err := sc.InstallCanonicalSkill("demo", "---\nname: demo\n---\nchanged\n", true); err != nil || !changed {
		t.Fatalf("force install: %v changed=%v", err, changed)
	}
	// Undo should restore the previous canonical content through the skill snapshot.
	if _, err := sc.UndoLast(); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(file); !strings.Contains(string(raw), "hello") {
		t.Fatalf("undo did not restore canonical skill: %q", raw)
	}
	if _, err := sc.RedoLast(); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(file); !strings.Contains(string(raw), "changed") {
		t.Fatalf("redo did not restore canonical skill: %q", raw)
	}
}

func TestPreviewSkillSyncChangesAndNoPrune(t *testing.T) {
	home := t.TempDir()
	sc := NewWithHome(home)
	// Existing conflict in claude's target directory.
	target := filepath.Join(home, ".claude", "skills", "toolkitbox")
	writeTestFile(t, filepath.Join(target, "SKILL.md"), "existing\n")
	opts := SyncSkillsOptions{Tools: []string{"claude"}, OnlySkills: []string{"toolkitbox"}, NoPrune: true}
	changes, err := sc.PreviewSkillSyncChanges("toolkitbox", opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Action != "conflict" {
		t.Fatalf("preview conflict = %+v", changes)
	}
	opts.Force = true
	changes, err = sc.PreviewSkillSyncChanges("toolkitbox", opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 || changes[0].Action != "backup-link" {
		t.Fatalf("forced preview = %+v", changes)
	}

	// NoPrune leaves another canonical skill's link untouched when syncing one skill.
	otherCanonical := filepath.Join(sc.CanonicalSkillsDir(false), "other")
	writeTestFile(t, filepath.Join(otherCanonical, "SKILL.md"), "---\nname: other\n---\n")
	if _, changed, err := sc.InstallCanonicalSkill("toolkitbox", "---\nname: toolkitbox\n---\n", true); err != nil || !changed {
		t.Fatalf("install toolkitbox: %v", err)
	}
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude"}, Force: true}); err != nil {
		t.Fatal(err)
	}
	otherLink := filepath.Join(home, ".claude", "skills", "other")
	if _, err := os.Lstat(otherLink); err != nil {
		t.Fatalf("other skill should be linked first: %v", err)
	}
	if _, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude"}, OnlySkills: []string{"toolkitbox"}, NoPrune: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(otherLink); err != nil {
		t.Fatalf("NoPrune should leave unselected link alone: %v", err)
	}
}
