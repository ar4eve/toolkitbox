package scanner

import "testing"

func TestSetupDemoHomeIsolatedAndScannable(t *testing.T) {
	home, cleanup, err := SetupDemoHome()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	sc := NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	snap := sc.Snapshot()
	if len(snap.MCPServers) == 0 || len(snap.Skills) == 0 || len(snap.Agents) == 0 {
		t.Fatalf("demo fixture incomplete: mcp=%d skills=%d agents=%d", len(snap.MCPServers), len(snap.Skills), len(snap.Agents))
	}
	if len(snap.Errors) != 0 {
		t.Fatalf("demo fixture has scan errors: %+v", snap.Errors)
	}
	cleanup()
}
