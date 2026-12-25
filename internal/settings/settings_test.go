package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingAndNormalize(t *testing.T) {
	home := t.TempDir()
	st, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if !st.FollowBackground() {
		t.Error("missing follow_bg should default to following background")
	}
	n := Normalize(st)
	if n.ProbeWorkers != 4 || n.BackupRetention != 10 {
		t.Errorf("defaults wrong: %+v", n)
	}
	if n.FollowBackground() != true {
		t.Error("Normalize should preserve follow background default")
	}

	path := Path(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"theme":"nord","follow_bg":false,"probe_workers":99,"backup_retention":500,"default_profile":"work"}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err = Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if st.Theme != "nord" || st.FollowBackground() || st.DefaultProfile != "work" {
		t.Errorf("loaded settings wrong: %+v", st)
	}
	n = Normalize(st)
	if n.ProbeWorkers != 16 || n.BackupRetention != 100 {
		t.Errorf("clamps wrong: %+v", n)
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	home := t.TempDir()
	path := Path(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(home); err == nil {
		t.Error("expected error for invalid config.json")
	}
}
