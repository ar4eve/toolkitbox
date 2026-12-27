package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSyncCanonicalSkillsManagedCopyFallback(t *testing.T) {
	home, source := setupSkillSyncHome(t)
	oldSymlink := symlinkFn
	symlinkFn = func(string, string) error { return errors.New("symlink privilege not held") }
	t.Cleanup(func() { symlinkFn = oldSymlink })

	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	targets := []string{filepath.Join(home, ".claude", "skills", "alpha"), filepath.Join(home, ".agents", "skills", "alpha")}
	changes, err := sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(changesByAction(changes, "copy")); got != 2 {
		t.Fatalf("copy actions = %d, want 2: %+v", got, changes)
	}
	for _, dir := range targets {
		fi, err := os.Lstat(dir)
		if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("%s should be a real managed copy dir: fi=%v err=%v", dir, fi, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
			t.Fatalf("managed copy missing SKILL.md: %v", err)
		}
	}
	if len(sc.loadSkillCopies()) != 2 {
		t.Fatalf("managed copy state not recorded: %+v", sc.loadSkillCopies())
	}

	// Re-sync with unchanged source is a no-op for managed copies.
	changes, err = sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(changesByAction(changes, "ok")); got != 2 {
		t.Fatalf("unchanged managed copies should be ok, got %d: %+v", got, changes)
	}

	// Changing the canonical source updates managed copies without --force.
	writeTestFile(t, filepath.Join(source, "SKILL.md"), "---\nname: alpha\ndescription: updated\n---\n# Changed\n")
	changes, err = sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(changesByAction(changes, "recopy")); got != 2 {
		t.Fatalf("recopy actions = %d, want 2: %+v", got, changes)
	}
	raw, err := os.ReadFile(filepath.Join(targets[0], "SKILL.md"))
	if err != nil || string(raw) != "---\nname: alpha\ndescription: updated\n---\n# Changed\n" {
		t.Fatalf("managed copy not updated: %q %v", raw, err)
	}

	// Adding another canonical skill prunes stale managed copies safely.
	writeTestFile(t, filepath.Join(home, ".toolkitbox", "skills", "beta", "SKILL.md"), "---\nname: beta\ndescription: second\n---\n")
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	changes, err = sc.SyncCanonicalSkills(SyncSkillsOptions{Tools: []string{"claude", "cursor"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(changesByAction(changes, "unlink")); got != 2 {
		t.Fatalf("stale managed copy unlink actions = %d, want 2: %+v", got, changes)
	}
	for _, dir := range targets {
		if _, err := os.Lstat(dir); !os.IsNotExist(err) {
			t.Fatalf("stale managed copy still exists at %s: %v", dir, err)
		}
	}
	state := sc.loadSkillCopies()
	if len(state) != 2 {
		t.Fatalf("expected only beta managed copies in state, got: %+v", state)
	}
	for link := range state {
		if filepath.Base(link) != "beta" {
			t.Errorf("stale alpha copy still tracked: %s", link)
		}
	}
}
