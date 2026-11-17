package secrets

import (
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func snapshotWithSecrets() scanner.Snapshot {
	const token = "ghp_abcdefghijklmnopqrstuvwxyz"
	server := config.MCPServer{
		Name:    "github",
		Tool:    "claude",
		Env:     map[string]string{"GITHUB_TOKEN": token, "NODE_ENV": "production"},
		Headers: map[string]string{"Authorization": "Bearer " + token, "Accept": "application/json"},
	}
	return scanner.Snapshot{
		Tools:      []config.Tool{{Name: "claude", MCPServers: []config.MCPServer{server}}},
		MCPServers: []config.MCPServer{server},
	}
}

func TestSanitizeSnapshotMasksBothCopies(t *testing.T) {
	snap := snapshotWithSecrets()
	out := SanitizeSnapshot(snap)

	if out.Tools[0].MCPServers[0].Env["GITHUB_TOKEN"] == snap.Tools[0].MCPServers[0].Env["GITHUB_TOKEN"] {
		t.Error("per-tool env secret was not masked")
	}
	if out.MCPServers[0].Headers["Authorization"] == snap.MCPServers[0].Headers["Authorization"] {
		t.Error("global headers secret was not masked")
	}
}

func TestSanitizeSnapshotKeepsBenignValues(t *testing.T) {
	out := SanitizeSnapshot(snapshotWithSecrets())

	if got := out.MCPServers[0].Env["NODE_ENV"]; got != "production" {
		t.Errorf("benign env value changed: %q", got)
	}
	if got := out.MCPServers[0].Headers["Accept"]; got != "application/json" {
		t.Errorf("benign header changed: %q", got)
	}
}

func TestSanitizeSnapshotDoesNotMutateInput(t *testing.T) {
	snap := snapshotWithSecrets()
	original := snap.MCPServers[0].Env["GITHUB_TOKEN"]

	_ = SanitizeSnapshot(snap)

	if snap.MCPServers[0].Env["GITHUB_TOKEN"] != original {
		t.Error("sanitizing must not mutate the source snapshot")
	}
}

func TestSanitizeSnapshotHandlesEmpty(t *testing.T) {
	out := SanitizeSnapshot(scanner.Snapshot{})
	if len(out.Tools) != 0 || len(out.MCPServers) != 0 {
		t.Errorf("empty snapshot changed: %+v", out)
	}
}
