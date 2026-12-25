package scanner

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestHandshakeSequenceAndNotifications(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "stdin.log")
	script := `#!/bin/sh
read l1
echo "$l1" >> ` + log + `
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28","capabilities":{},"serverInfo":{"name":"strict","version":"1.0"}}}'
read l2
echo "$l2" >> ` + log + `
read l3
echo "$l3" >> ` + log + `
printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"a"},{"name":"b"}]}}'
`
	path := filepath.Join(dir, "strict.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := ProbeServerDetailed(config.MCPServer{Name: "strict", Command: "sh", Args: []string{path}})
	if r.Status != "ok" || r.Tools != 2 || !strings.Contains(r.Message, "2 tools") {
		t.Fatalf("probe = %+v", r)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 client messages, got %d:\n%s", len(lines), raw)
	}
	if !strings.Contains(lines[0], `"method":"initialize"`) || !strings.Contains(lines[0], `"protocolVersion":"2026-07-28"`) {
		t.Errorf("line 1 should be initialize with current protocol: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"method":"notifications/initialized"`) || strings.Contains(lines[1], `"id"`) {
		t.Errorf("line 2 should be notifications/initialized without id: %s", lines[1])
	}
	if !strings.Contains(lines[2], `"method":"tools/list"`) || !strings.Contains(lines[2], `"id":2`) {
		t.Errorf("line 3 should be tools/list id 2: %s", lines[2])
	}
}

func TestHandshakeErrorResponseIsFailure(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
read l1
printf '%s\n' '{"jsonrpc":"2.0","id":1,"error":{"code":-32600,"message":"not initialized"}}'
`
	path := filepath.Join(dir, "err.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := ProbeServerDetailed(config.MCPServer{Name: "err", Command: "sh", Args: []string{path}})
	if r.Status != "fail" {
		t.Fatalf("error response must fail, got %+v", r)
	}
	if !strings.Contains(r.Message, "not initialized") {
		t.Errorf("message should surface JSON-RPC error: %q", r.Message)
	}
}

func TestHandshakeToolsListErrorIsFailure(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
read l1
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"capabilities":{},"serverInfo":{"name":"x"}}}'
read l2
read l3
printf '%s\n' '{"jsonrpc":"2.0","id":2,"error":{"code":-32601,"message":"tools/list broken"}}'
`
	path := filepath.Join(dir, "badtools.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := ProbeServerDetailed(config.MCPServer{Name: "bad", Command: "sh", Args: []string{path}})
	if r.Status != "fail" || !strings.Contains(r.Message, "tools/list") {
		t.Fatalf("tools/list error must fail: %+v", r)
	}
}

func TestRemoteProbeCountsToolsAndSession(t *testing.T) {
	var gotSession, gotProto string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gotProto = r.Header.Get("MCP-Protocol-Version")
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "sess-1")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2026-07-28","capabilities":{},"serverInfo":{"name":"remote","version":"1.0"}}}`))
		case "notifications/initialized":
			gotSession = r.Header.Get("Mcp-Session-Id")
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			gotSession = r.Header.Get("Mcp-Session-Id")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"a"},{"name":"b"}]}}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	r := ProbeServerDetailed(config.MCPServer{Name: "r", URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer test"}})
	if r.Status != "ok" || r.Tools != 2 {
		t.Fatalf("remote probe = %+v", r)
	}
	if r.Message != "2 tools · remote 1.0" {
		t.Errorf("message = %q", r.Message)
	}
	if gotProto != "2026-07-28" {
		t.Errorf("protocol header = %q", gotProto)
	}
	if gotSession != "sess-1" {
		t.Errorf("session header not forwarded: %q", gotSession)
	}
}

func TestRemoteGetFallbackSendsHeaders(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	r := ProbeServerDetailed(config.MCPServer{Name: "r", URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer test"}})
	if r.Status != "ok" {
		t.Fatalf("GET fallback should be ok: %+v", r)
	}
	if gotAuth != "Bearer test" {
		t.Errorf("GET fallback dropped auth headers: %q", gotAuth)
	}
}
