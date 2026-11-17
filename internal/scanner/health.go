package scanner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// healthResult is transient (not persisted), stored in MCPServer.Health fields
// after a check. Scanner holds no extra state; Update writes directly into
// snap.MCPServers slice.

func healthCheckRemote(url string, headers map[string]string) (string, string, int) {
	// Streamable-HTTP style: POST a JSON-RPC initialize. The stored
	// headers (the server's own auth, parsed from the user's config)
	// are sent back to that same endpoint — never anywhere else.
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
	raw, _ := json.Marshal(initReq)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	post, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(raw))
	post.Header.Set("Content-Type", "application/json")
	post.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range headers {
		post.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(post)
	if err != nil {
		return "fail", firstLine(err.Error()), 0
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
	text := string(body)
	switch {
	case resp.StatusCode == 404 || resp.StatusCode == 405:
		// Not a POST endpoint: fall back to the legacy GET liveness.
		return healthCheckRemoteGet(url)
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		// RFC 9728 protected-resource challenge. These servers need an
		// OAuth browser flow that toolkitbox cannot perform; a static
		// token from config is not enough. Report it as unverified, not
		// as a broken server.
		if challenge := resp.Header.Get("WWW-Authenticate"); strings.Contains(strings.ToLower(challenge), "bearer") {
			return "auth", "OAuth authorization required - toolkitbox cannot complete browser sign-in", 0
		}
		return "fail", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		// Count before the generic handshake branch: a tools/list response
		// also contains "result", which used to hide the real tool count.
		if n := countToolsJSON(text); n > 0 {
			return "ok", fmt.Sprintf("%d tools", n), n
		}
		if strings.Contains(text, "\"tools\"") || strings.Contains(text, "\"result\"") || strings.Contains(text, "\"capabilities\"") {
			return "ok", "handshake ok", 0
		}
		return "ok", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
	default:
		return "fail", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
	}
}

// healthCheckRemoteGet is the legacy liveness fallback for endpoints
// that don't accept POST initialize (plain SSE/GET servers).
func healthCheckRemoteGet(url string) (string, string, int) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "fail", firstLine(err.Error()), 0
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return "ok", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
	}
	return "fail", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
}

// countToolsJSON counts tools in a tools/list-shaped payload without a
// full JSON-RPC parse (bodies may be SSE streams with data: prefixes).
func countToolsJSON(text string) int {
	var v struct {
		Result *struct {
			Tools []any `json:"tools"`
		} `json:"result"`
	}
	// Try raw JSON first, then each SSE data: line.
	if json.Unmarshal([]byte(text), &v) == nil && v.Result != nil {
		return len(v.Result.Tools)
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if line == "" || line[0] != '{' {
			continue
		}
		var w struct {
			Result *struct {
				Tools []any `json:"tools"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(line), &w) == nil && w.Result != nil && len(w.Result.Tools) > 0 {
			return len(w.Result.Tools)
		}
	}
	return 0
}

func healthCheckStdio(cmd string, args []string, env map[string]string) (string, string, int) {
	if cmd == "" {
		return "", "no command", 0
	}
	// JSON-RPC initialize + tools/list over stdin/stdout. Note: this
	// speaks newline-delimited JSON-RPC only; servers using
	// Content-Length framing (HTTP-style) won't handshake here.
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
	listReq := map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
		"params":  map[string]any{},
	}
	rawList, _ := json.Marshal(listReq)
	rawList = append(rawList, '\n')
	combined := append(rawReq, rawList...)

	// Persistent servers don't exit: bound the whole probe, kill on
	// success or timeout. Env from the server config is passed so
	// key-gated servers (Bearer tokens, paths) can actually start.
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	hsCmd := exec.CommandContext(ctx, cmd, args...)
	if len(env) > 0 {
		full := os.Environ()
		for k, v := range env {
			full = append(full, k+"="+v)
		}
		hsCmd.Env = full
	}
	stdin, err := hsCmd.StdinPipe()
	if err != nil {
		return "fail", err.Error(), 0
	}
	stdout, err := hsCmd.StdoutPipe()
	if err != nil {
		return "fail", err.Error(), 0
	}
	var errBuf bytes.Buffer
	hsCmd.Stderr = &errBuf
	if err := hsCmd.Start(); err != nil {
		return "fail", err.Error(), 0
	}
	go func() {
		_, _ = stdin.Write(combined)
		_ = stdin.Close()
	}()
	tools, serverName, rawBytes := readHandshake(stdout, 6*time.Second)
	cancel() // kill the (usually persistent) server
	_ = hsCmd.Wait()

	if tools > 0 {
		msg := fmt.Sprintf("%d tools", tools)
		if serverName != "" {
			msg += " · " + serverName
		}
		return "ok", msg, tools
	}
	if rawBytes > 0 {
		// Responded but no parseable tools/list (framing mismatch,
		// --help-style CLI): alive, but not confirmed MCP.
		return "ok", fmt.Sprintf("%d bytes", rawBytes), 0
	}
	if ctx.Err() == context.DeadlineExceeded {
		return "fail", "timeout", 0
	}
	if s := strings.TrimSpace(errBuf.String()); s != "" {
		return "fail", firstLine(s), 0
	}
	return "fail", "no tools response", 0
}

// handshakeLine is the subset of JSON-RPC we need from a probe.
type handshakeLine struct {
	ID     any `json:"id"`
	Result *struct {
		Tools      []any `json:"tools"`
		ServerInfo *struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	} `json:"result"`
}

// readHandshake scans stdout lines until the deadline, counting tools
// from the tools/list response (id 2) and noting the server name from
// initialize (id 1). Returns tool count, server name, total bytes.
func readHandshake(stdout io.Reader, timeout time.Duration) (int, string, int) {
	type lineRes struct {
		line string
		ok   bool
	}
	lines := make(chan lineRes)
	go func() {
		defer close(lines)
		br := bufio.NewReader(stdout)
		for {
			line, err := br.ReadString('\n')
			if line != "" {
				lines <- lineRes{line: line, ok: true}
			}
			if err != nil {
				return
			}
		}
	}()
	deadline := time.After(timeout)
	tools, bytes := 0, 0
	serverName := ""
	for {
		select {
		case lr, open := <-lines:
			if !open {
				return tools, serverName, bytes
			}
			bytes += len(lr.line)
			var hl handshakeLine
			if json.Unmarshal([]byte(lr.line), &hl) != nil || hl.Result == nil {
				continue
			}
			switch fmt.Sprintf("%v", hl.ID) {
			case "2":
				tools += len(hl.Result.Tools)
			case "1":
				if si := hl.Result.ServerInfo; si != nil && si.Name != "" {
					serverName = si.Name
					if si.Version != "" {
						serverName += " " + si.Version
					}
				}
			}
			if tools > 0 && serverName != "" {
				return tools, serverName, bytes
			}
		case <-deadline:
			return tools, serverName, bytes
		}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

// ProbeResult is the structured outcome of a health probe. Tools is the
// number of tool definitions the server exposed via tools/list.
type ProbeResult struct {
	Status  string // "ok", "fail", or "" when there is nothing to probe
	Message string
	Tools   int
}

// ProbeServerDetailed runs the health probe for a server copy WITHOUT
// mutating the snapshot, so it is safe from a background tea.Cmd goroutine.
func ProbeServerDetailed(m config.MCPServer) ProbeResult {
	if m.URL != "" {
		status, msg, tools := healthCheckRemote(m.URL, m.Headers)
		return ProbeResult{Status: status, Message: msg, Tools: tools}
	}
	status, msg, tools := healthCheckStdio(m.Command, m.Args, m.Env)
	return ProbeResult{Status: status, Message: msg, Tools: tools}
}

// ProbeServer keeps the original two-value API for the TUI and older callers.
func ProbeServer(m config.MCPServer) (string, string) {
	r := ProbeServerDetailed(m)
	return r.Status, r.Message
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
