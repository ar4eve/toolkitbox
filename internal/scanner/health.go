package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/toolkitbox/toolkitbox/internal/config"
)

// healthResult is transient (not persisted), stored in MCPServer.Health fields
// after a check. Scanner holds no extra state; Update writes directly into
// snap.MCPServers slice.

func healthCheckRemote(url string) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "fail", err.Error()
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return "ok", fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return "fail", fmt.Sprintf("HTTP %d", resp.StatusCode)
}

func healthCheckStdio(cmd string, args []string) (string, string) {
	if cmd == "" {
		return "", "no command"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// JSON-RPC initialize + tools/list over stdin/stdout. Note: this speaks
	// newline-delimited JSON-RPC only; servers using Content-Length framing
	// (HTTP-style) won't handshake here and report "no tools response".
	initReq := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "toolkitbox", "version": "health"},
		},
	}
	rawReq, _ := json.Marshal(initReq)
	rawReq = append(rawReq, '\n')
	// tools/list follow
	listReq := map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
		"params":  map[string]any{},
	}
	rawList, _ := json.Marshal(listReq)
	rawList = append(rawList, '\n')
	combined := append(rawReq, rawList...)

	// Use separate exec for handshake
	hsCmd := exec.CommandContext(ctx, cmd, args...)
	hsCmd.Stdin = bytes.NewReader(combined)
	var out bytes.Buffer
	var errBuf bytes.Buffer
	hsCmd.Stdout = &out
	hsCmd.Stderr = &errBuf
	if err := hsCmd.Run(); err != nil {
		// fallback: try --help quickly (for CLIs that aren't pure MCP)
		if strings.Contains(err.Error(), "executable file not found") {
			return "fail", err.Error()
		}
		// some servers exit non-zero on handshake but still respond
		if out.Len() == 0 {
			return "fail", strings.TrimSpace(errBuf.String() + ": " + err.Error())
		}
	}
	text := out.String()
	if strings.Contains(text, "\"tools\"") || strings.Contains(text, "\"result\"") || strings.Contains(text, "\"capabilities\"") {
		return "ok", "handshake ok"
	}
	if strings.Contains(text, "tools/list") || out.Len() > 0 {
		return "ok", fmt.Sprintf("%d bytes", out.Len())
	}
	if ctx.Err() == context.DeadlineExceeded {
		return "fail", "timeout"
	}
	return "fail", "no tools response"
}

// ProbeServer runs the health probe for a server copy WITHOUT mutating the
// snapshot, so it is safe to call from a background tea.Cmd goroutine.
// The caller applies the result on the main thread via SetHealth.
func ProbeServer(m config.MCPServer) (string, string) {
	if m.URL != "" {
		return healthCheckRemote(m.URL)
	}
	return healthCheckStdio(m.Command, m.Args)
}

// SetHealth records a probe result in both the global list and the
// per-tool copy. Must be called on the main (Update) thread.
func (s *Scanner) SetHealth(tool, name, h, msg string) {
	for i := range s.snap.MCPServers {
		m := &s.snap.MCPServers[i]
		if m.Tool == tool && m.Name == name {
			m.Health, m.HealthMsg = h, msg
		}
	}
	for ti := range s.snap.Tools {
		for mi := range s.snap.Tools[ti].MCPServers {
			m := &s.snap.Tools[ti].MCPServers[mi]
			if m.Tool == tool && m.Name == name {
				m.Health, m.HealthMsg = h, msg
			}
		}
	}
}

// CheckHealth mutates snap.MCPServers health fields for a single server by index.
// If server is remote (URL), probes HTTP. Otherwise probes stdio command.
// Returns health, message.
func (s *Scanner) CheckHealth(idx int) (string, string) {
	if idx < 0 || idx >= len(s.snap.MCPServers) {
		return "", "out of range"
	}
	m := s.snap.MCPServers[idx] // copy: probe before mutating
	h, msg := ProbeServer(m)
	s.SetHealth(m.Tool, m.Name, h, msg)
	return h, msg
}

// CheckHealthAll probes each server sequentially (cheap, runs in background goroutine via tea.Cmd).
func (s *Scanner) CheckHealthAll() {
	for i := range s.snap.MCPServers {
		s.CheckHealth(i)
	}
}
