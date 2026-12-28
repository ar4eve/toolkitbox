package scanner

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// TestModelSyncToggleUndoRedoInvariants drives the same state machine as the
// TUI over randomized operation sequences and checks the invariants we promise
// users: unknown config fields survive, every write is backed up, undo/redo
// restore exact bytes, and the config always remains valid JSON.
func TestModelSyncToggleUndoRedoInvariants(t *testing.T) {
	cursor := config.FindToolByName("cursor")
	for seed := int64(0); seed < 8; seed++ {
		home := t.TempDir()
		cfgPath := cursor.GetMCPServersPath(home)
		seedBytes := []byte("{\n  \"mcpServers\": {},\n  \"keep\": \"me\"\n}\n")
		writeTestFile(t, cfgPath, string(seedBytes))
		writeTestFile(t, filepath.Join(home, ".toolkitbox", "canonical.json"),
			`{"servers":{"fs":{"name":"fs","command":"npx","args":["-y","server-fs@1.2.3"]}}}`)

		sc := NewWithHome(home)
		if err := sc.ScanAll(); err != nil {
			t.Fatal(err)
		}
		snapshots := [][]byte{append([]byte(nil), seedBytes...)}
		cur := 0
		rng := rand.New(rand.NewSource(seed))
		for step := 0; step < 24; step++ {
			op := rng.Intn(4)
			switch op {
			case 0, 1: // apply: sync or toggle, whichever is meaningful
				if _, ok := findServerForTool(sc.MCPServers(), "cursor", "fs"); !ok {
					if _, err := sc.SyncCanonicalOptions(SyncOptions{Targets: []string{"cursor"}}); err != nil {
						t.Fatalf("seed %d step %d sync: %v", seed, step, err)
					}
				} else {
					srv, _ := findServerForTool(sc.MCPServers(), "cursor", "fs")
					if err := sc.ApplyServerToggle(srv, !srv.Enabled); err != nil {
						t.Fatalf("seed %d step %d toggle: %v", seed, step, err)
					}
				}
				if err := sc.ScanAll(); err != nil {
					t.Fatal(err)
				}
				after, err := os.ReadFile(cfgPath)
				if err != nil {
					t.Fatal(err)
				}
				// Applying branches history: drop old redo snapshots.
				snapshots = append(snapshots[:cur+1], append([]byte(nil), after...))
				cur++
				var data map[string]any
				if err := json.Unmarshal(after, &data); err != nil {
					t.Fatalf("seed %d step %d config became invalid JSON: %v", seed, step, err)
				}
				if data["keep"] != "me" {
					t.Fatalf("seed %d step %d lost unknown field: %s", seed, step, after)
				}
				if !strings.Contains(string(after), `"fs"`) {
					t.Fatalf("seed %d step %d missing canonical server: %s", seed, step, after)
				}
				assertBackupExists(t, home, t.Name())
			case 2: // undo
				if sc.HistoryLen() == 0 || cur == 0 {
					continue
				}
				if _, err := sc.UndoLast(); err != nil {
					t.Fatalf("seed %d step %d undo: %v", seed, step, err)
				}
				cur--
				got, err := os.ReadFile(cfgPath)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != string(snapshots[cur]) {
					t.Fatalf("seed %d step %d undo bytes mismatch", seed, step)
				}
				if !strings.Contains(string(got), `"keep"`) {
					t.Fatalf("seed %d step %d undo lost unknown field", seed, step)
				}
				if err := sc.ScanAll(); err != nil {
					t.Fatal(err)
				}
			case 3: // redo
				if sc.RedoLen() == 0 || cur+1 >= len(snapshots) {
					continue
				}
				if _, err := sc.RedoLast(); err != nil {
					t.Fatalf("seed %d step %d redo: %v", seed, step, err)
				}
				cur++
				got, err := os.ReadFile(cfgPath)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != string(snapshots[cur]) {
					t.Fatalf("seed %d step %d redo bytes mismatch", seed, step)
				}
				if err := sc.ScanAll(); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func assertBackupExists(t *testing.T, home, label string) {
	t.Helper()
	backups := filepath.Join(home, ".toolkitbox", "backups")
	entries, err := os.ReadDir(backups)
	if err != nil {
		t.Fatalf("%s: backups directory missing: %v", label, err)
	}
	if len(entries) == 0 {
		t.Fatalf("%s: no backup written", label)
	}
}
