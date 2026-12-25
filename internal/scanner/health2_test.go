package scanner

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func writeFakeMCPServer(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no shell available")
	}
	script := "#!/bin/sh\n" +
		"read l1\n" +
		"echo '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"2026-07-28\",\"capabilities\":{},\"serverInfo\":{\"name\":\"fake\",\"version\":\"9.9\"}}}'\n" +
		"read l2\nread l3\n" +
		"echo '{\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"tools\":[{\"name\":\"a\"},{\"name\":\"b\"},{\"name\":\"c\"},{\"name\":\"d\"}]}}'\n"
	p := filepath.Join(t.TempDir(), "fake-mcp.sh")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHandshakeStdioCountsTools(t *testing.T) {
	sh := writeFakeMCPServer(t)
	h, msg := ProbeServer(config.MCPServer{Name: "f", Command: "sh", Args: []string{sh}})
	if h != "ok" {
		t.Fatalf("fake server should be ok, got %q (%s)", h, msg)
	}
	if msg != "4 tools · fake 9.9" {
		t.Errorf("unexpected handshake summary: %q", msg)
	}
}

func TestHandshakeStdioEnvPassthrough(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no shell available")
	}
	// Server exits 0 only when the gated env var is present: proves
	// config Env reaches the probed process.
	script := "#!/bin/sh\nread l1\n" +
		"[ -n \"$TKBOX_PROBE_KEY\" ] || exit 1\n" +
		"echo '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"capabilities\":{}}}'\n" +
		"read l2\nread l3\n" +
		"echo '{\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"tools\":[{\"name\":\"x\"}]}}'\n"
	p := filepath.Join(t.TempDir(), "gated.sh")
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h, _ := ProbeServer(config.MCPServer{Name: "g", Command: "sh", Args: []string{p}})
	if h != "fail" {
		t.Errorf("gated server without env should fail, got %q", h)
	}
	h, msg := ProbeServer(config.MCPServer{Name: "g", Command: "sh", Args: []string{p}, Env: map[string]string{"TKBOX_PROBE_KEY": "1"}})
	if h != "ok" || msg != "1 tools" {
		t.Errorf("gated server with env should report 1 tool, got %q (%s)", h, msg)
	}
}

func TestHandshakeRemotePostWithHeaders(t *testing.T) {
	var gotAuth, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotMethod = r.Header.Get("Authorization"), r.Method
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","capabilities":{}}}`))
	}))
	defer srv.Close()
	h, _ := ProbeServer(config.MCPServer{Name: "r", URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer test"}})
	if h != "ok" {
		t.Errorf("POST initialize should be ok, got %q", h)
	}
	if gotMethod != "POST" {
		t.Errorf("expected POST, got %s", gotMethod)
	}
	if gotAuth != "Bearer test" {
		t.Errorf("stored headers must be forwarded, got %q", gotAuth)
	}
}

func TestHandshakeRemoteGetFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	h, msg := ProbeServer(config.MCPServer{Name: "r", URL: srv.URL})
	if h != "ok" {
		t.Errorf("405 POST should fall back to GET, got %q (%s)", h, msg)
	}
}
