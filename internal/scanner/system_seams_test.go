package scanner

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/system"
)

func TestProbeServerDetailedWithFakeServices(t *testing.T) {
	calls := 0
	gotAuth := ""
	sys := system.System{
		HTTP: system.FakeHTTP{DoFn: func(req *http.Request) (*http.Response, error) {
			calls++
			gotAuth = req.Header.Get("Authorization")
			status := http.StatusNotFound
			if req.Method == http.MethodGet {
				status = http.StatusOK
			}
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}},
		Commands: system.FakeCommander{CommandFn: func(context.Context, string, []string, []string) system.Process {
			return &system.FakeProcess{StartErr: errors.New("fake command must not run")}
		}},
	}
	res := ProbeServerDetailedWith(config.MCPServer{
		Name:    "remote",
		URL:     "https://api.example.test/mcp",
		Headers: map[string]string{"Authorization": "Bearer test-token"},
	}, sys)
	if res.Status != "ok" {
		t.Fatalf("fake HTTP probe status = %q, msg=%q", res.Status, res.Message)
	}
	if calls == 0 || gotAuth != "Bearer test-token" {
		t.Fatalf("fake HTTP calls=%d auth=%q", calls, gotAuth)
	}
	// Stdio probes must use the fake commander rather than executing the host command.
	res = ProbeServerDetailedWith(config.MCPServer{Name: "stdio", Command: "definitely-not-a-real-binary"}, sys)
	if res.Status != "fail" || !strings.Contains(res.Message, "fake command must not run") {
		t.Fatalf("fake command probe = %q %q", res.Status, res.Message)
	}
}

func TestScanCacheHitsAndInvalidates(t *testing.T) {
	home := t.TempDir()
	fs := system.NewMemoryFS()
	path := config.FindToolByName("cursor").GetMCPServersPath(home)
	fs.SetFile(path, `{"mcpServers":{"one":{"command":"npx","args":["-y","one@1.0.0"]}},"keep":"me"}`)
	sc := NewWithSystem(home, system.System{FS: fs})
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	h1, m1 := sc.ScanCacheStats()
	if m1 == 0 {
		t.Fatal("expected a parse cache miss on first scan")
	}
	if len(sc.MCPServers()) == 0 || sc.MCPServers()[0].Name != "one" {
		t.Fatalf("first scan servers = %+v", sc.MCPServers())
	}
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	h2, m2 := sc.ScanCacheStats()
	if h2 <= h1 || m2 != m1 {
		t.Fatalf("second scan should be cache hits: before=%d/%d after=%d/%d", h1, m1, h2, m2)
	}
	// Same length, different content must invalidate by digest, not just size/mtime.
	fs.SetFile(path, `{"mcpServers":{"two":{"command":"npx","args":["-y","two@1.0.0"]}},"keep":"me"}`)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	_, m3 := sc.ScanCacheStats()
	if m3 != m2+1 {
		t.Fatalf("changed content should miss once: before=%d after=%d", m2, m3)
	}
	if len(sc.MCPServers()) == 0 || sc.MCPServers()[0].Name != "two" {
		t.Fatalf("changed file did not update scan: %+v", sc.MCPServers())
	}
	// Malformed config is cached too and stays visible as a scan error.
	fs.SetFile(path, `{not-json`)
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	if len(sc.Snapshot().Errors) == 0 {
		t.Fatal("expected parse error after malformed config")
	}
	_, m4 := sc.ScanCacheStats()
	if err := sc.ScanAll(); err != nil {
		t.Fatal(err)
	}
	_, m5 := sc.ScanCacheStats()
	if m5 != m4 {
		t.Fatalf("malformed config should be cached, misses %d -> %d", m4, m5)
	}
}
