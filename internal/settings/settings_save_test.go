package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSavePersistsNormalizedAndPrivate(t *testing.T) {
	home := t.TempDir()
	in := Settings{Theme: "nord", Mode: "light", ProbeWorkers: 0, BackupRetention: 500}
	if err := Save(home, in); err != nil {
		t.Fatal(err)
	}
	path := Path(home)
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("settings mode = %o, want 600", fi.Mode().Perm())
	}
	got, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	got = Normalize(got)
	if got.Theme != "nord" || got.Mode != "light" || got.ProbeWorkers != 4 || got.BackupRetention != 100 {
		t.Fatalf("unexpected persisted settings: %+v", got)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp file left behind: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeMode(t *testing.T) {
	cases := map[string]string{"": "auto", "dark": "dark", " DARK ": "dark", "light": "light", "nonsense": "auto"}
	for in, want := range cases {
		if got := NormalizeMode(in); got != want {
			t.Errorf("NormalizeMode(%q) = %q, want %q", in, got, want)
		}
	}
}
