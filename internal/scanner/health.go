package scanner

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/system"
)

// Current MCP specification version (2026-07-28). Servers negotiate down
// when they only speak older revisions.
const mcpProbeProtocol = "2026-07-28"

var errProbeTimeout = errors.New("timeout")

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcEnvelope struct {
	ID     any            `json:"id"`
	Result map[string]any `json:"result"`
	Error  *rpcError      `json:"error"`
}

// parseRPCJSON decodes a JSON-RPC envelope from raw JSON or an SSE data:
// line. Returns false for non-RPC output (help text, banners, errors).
func parseRPCJSON(text string) (*rpcEnvelope, bool) {
	try := func(s string) (*rpcEnvelope, bool) {
		s = strings.TrimSpace(s)
		if s == "" || s[0] != '{' {
			return nil, false
		}
		var env rpcEnvelope
		if json.Unmarshal([]byte(s), &env) != nil {
			return nil, false
		}
		if env.Result == nil && env.Error == nil {
			return nil, false
		}
		return &env, true
	}
	if env, ok := try(text); ok {
		return env, true
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "data:") {
			if env, ok := try(strings.TrimPrefix(line, "data:")); ok {
				return env, true
			}
		}
	}
	return nil, false
}

func rpcPayload(id any, method string, params map[string]any) []byte {
	req := map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
	}
	if id != nil {
		req["id"] = id
	}
	if params != nil {
		req["params"] = params
	}
	raw, _ := json.Marshal(req)
	return raw
}

func initializeParams() map[string]any {
	return map[string]any{
		"protocolVersion": mcpProbeProtocol,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "toolkitbox", "version": "health"},
	}
}

func serverLabel(result map[string]any) string {
	info, ok := result["serverInfo"].(map[string]any)
	if !ok {
		return ""
	}
	name, _ := info["name"].(string)
	version, _ := info["version"].(string)
	if name == "" {
		return ""
	}
	if version != "" {
		return name + " " + version
	}
	return name
}

// toolSchemaStats returns sorted tool names, total serialized bytes of tool
// definitions, and per-tool fingerprints (sha256 of name/description/schema)
// used to detect rug-pull changes between health checks.
func toolSchemaStats(result map[string]any) ([]string, int, map[string]string) {
	if result == nil {
		return nil, 0, nil
	}
	tools, ok := result["tools"].([]any)
	if !ok {
		return nil, 0, nil
	}
	names := make([]string, 0, len(tools))
	fps := make(map[string]string, len(tools))
	total := 0
	for _, t := range tools {
		m, ok := t.(map[string]any)
		if !ok {
			continue
		}
		raw, _ := json.Marshal(m)
		total += len(raw)
		name, _ := m["name"].(string)
		if name == "" {
			continue
		}
		sum := sha256.Sum256(raw)
		fps[name] = hex.EncodeToString(sum[:])
		names = append(names, name)
	}
	sort.Strings(names)
	return names, total, fps
}

func toolCount(result map[string]any) int {
	if result == nil {
		return 0
	}
	tools, ok := result["tools"].([]any)
	if !ok {
		return 0
	}
	return len(tools)
}

func rpcErrorText(env *rpcEnvelope) string {
	if env == nil || env.Error == nil {
		return ""
	}
	if env.Error.Message != "" {
		return fmt.Sprintf("JSON-RPC error %d: %s", env.Error.Code, env.Error.Message)
	}
	return fmt.Sprintf("JSON-RPC error %d", env.Error.Code)
}

func commandEnv(sys system.System, env map[string]string) []string {
	if len(env) == 0 {
		return nil
	}
	return system.MergeEnv(sys.Env.Environ(), env)
}

func postRPC(sys system.System, url string, headers map[string]string, sessionID string, payload []byte, timeout time.Duration) (*http.Response, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(payload))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", mcpProbeProtocol)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	resp, err := sys.HTTP.Do(req)
	if err != nil {
		return nil, nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 262144))
	_ = resp.Body.Close()
	return resp, body, nil
}

func isAuthChallenge(resp *http.Response) bool {
	if resp == nil || (resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden) {
		return false
	}
	challenge := strings.ToLower(resp.Header.Get("WWW-Authenticate"))
	return strings.Contains(challenge, "bearer")
}

func healthCheckRemoteLegacy(sys system.System, url string, headers map[string]string, namesOut *[]string, schemaOut *int, fpsOut *map[string]string) (string, string, int) {
	// Streamable-HTTP style: initialize, wait for its response, send
	// notifications/initialized, then tools/list. Stored headers (the
	// server's own auth from the user's config) are sent on every request
	// to that same endpoint, including the GET fallback.
	resp, body, err := postRPC(sys, url, headers, "", rpcPayload(1, "initialize", initializeParams()), 6*time.Second)
	if err != nil {
		return "fail", firstLine(err.Error()), 0
	}
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed:
		// Not a POST endpoint: fall back to the legacy GET liveness.
		s, m, t := healthCheckRemoteGet(sys, url, headers)
		return s, m, t
	case isAuthChallenge(resp):
		return "auth", "OAuth authorization required - toolkitbox cannot complete browser sign-in", 0
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return "fail", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return "fail", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
	}
	env, ok := parseRPCJSON(string(body))
	if !ok {
		return "fail", fmt.Sprintf("initialize: non-JSON-RPC response (HTTP %d)", resp.StatusCode), 0
	}
	if env.Error != nil {
		return "fail", "initialize: " + rpcErrorText(env), 0
	}
	if env.Result == nil {
		return "fail", "initialize: missing result", 0
	}
	label := serverLabel(env.Result)
	sessionID := resp.Header.Get("Mcp-Session-Id")

	// Best-effort initialized notification; some servers ignore it, some
	// require it before tools/list.
	notif := rpcPayload(nil, "notifications/initialized", nil)
	if nr, _, nerr := postRPC(sys, url, headers, sessionID, notif, 4*time.Second); nerr == nil {
		if isAuthChallenge(nr) {
			return "auth", "OAuth authorization required - toolkitbox cannot complete browser sign-in", 0
		}
	}

	listResp, listBody, lerr := postRPC(sys, url, headers, sessionID, rpcPayload(2, "tools/list", map[string]any{}), 6*time.Second)
	if lerr != nil {
		return "fail", "tools/list: " + firstLine(lerr.Error()), 0
	}
	if isAuthChallenge(listResp) {
		return "auth", "OAuth authorization required - toolkitbox cannot complete browser sign-in", 0
	}
	if listResp.StatusCode < 200 || listResp.StatusCode >= 300 {
		return "fail", fmt.Sprintf("tools/list: HTTP %d", listResp.StatusCode), 0
	}
	listEnv, ok := parseRPCJSON(string(listBody))
	if !ok {
		return "fail", "tools/list: non-JSON-RPC response", 0
	}
	if listEnv.Error != nil {
		return "fail", "tools/list: " + rpcErrorText(listEnv), 0
	}
	if listEnv.Result == nil {
		return "fail", "tools/list: missing result", 0
	}
	tools := toolCount(listEnv.Result)
	names, schemaBytes, fps := toolSchemaStats(listEnv.Result)
	if namesOut != nil {
		*namesOut = names
	}
	if schemaOut != nil {
		*schemaOut = schemaBytes
	}
	if fpsOut != nil {
		*fpsOut = fps
	}
	msg := fmt.Sprintf("%d tools", tools)
	if label != "" {
		msg += " · " + label
	}
	return "ok", msg, tools
}

// healthCheckRemoteGet is the legacy liveness fallback for endpoints
// that don't accept POST initialize (plain SSE/GET servers). It keeps
// sending the configured auth headers.
func healthCheckRemoteGet(sys system.System, url string, headers map[string]string) (string, string, int) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "fail", firstLine(err.Error()), 0
	}
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := sys.HTTP.Do(req)
	if err != nil {
		return "fail", firstLine(err.Error()), 0
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return "ok", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
	}
	if isAuthChallenge(resp) {
		return "auth", "OAuth authorization required - toolkitbox cannot complete browser sign-in", 0
	}
	return "fail", fmt.Sprintf("HTTP %d", resp.StatusCode), 0
}

// stdioLineReader turns a child process's stdout into a line channel.
// The done channel lets the reader exit promptly when a probe finishes
// early, avoiding the old unbuffered-channel goroutine leak.
type stdioLineReader struct {
	lines chan string
	done  chan struct{}
	once  sync.Once
}

func newStdioLineReader(r io.Reader) *stdioLineReader {
	lr := &stdioLineReader{lines: make(chan string, 16), done: make(chan struct{})}
	go func() {
		defer close(lr.lines)
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			select {
			case lr.lines <- sc.Text():
			case <-lr.done:
				return
			}
		}
	}()
	return lr
}

func (lr *stdioLineReader) close() {
	lr.once.Do(func() { close(lr.done) })
}

func readRPCResponse(lr *stdioLineReader, wantID string, timeout time.Duration) (*rpcEnvelope, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case line, ok := <-lr.lines:
			if !ok {
				return nil, io.EOF
			}
			env, ok := parseRPCJSON(line)
			if !ok {
				continue
			}
			if fmt.Sprintf("%v", env.ID) != wantID {
				continue
			}
			return env, nil
		case <-timer.C:
			return nil, errProbeTimeout
		}
	}
}

func healthCheckStdioLegacy(sys system.System, cmd string, args []string, env map[string]string, namesOut *[]string, schemaOut *int, fpsOut *map[string]string) (string, string, int) {
	if cmd == "" {
		return "", "no command", 0
	}
	// Proper MCP lifecycle over newline-delimited JSON-RPC:
	// initialize -> wait for response -> notifications/initialized ->
	// tools/list -> wait for response. Any error object, help text, or
	// silence is a failure, never a healthy "ok".
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	proc := sys.Commands.Command(ctx, cmd, args, commandEnv(sys, env))
	stdin, err := proc.StdinPipe()
	if err != nil {
		cancel()
		return "fail", err.Error(), 0
	}
	stdout, err := proc.StdoutPipe()
	if err != nil {
		cancel()
		return "fail", err.Error(), 0
	}
	var errBuf bytes.Buffer
	proc.SetStderr(&errBuf)
	if err := proc.Start(); err != nil {
		cancel()
		return "fail", err.Error(), 0
	}
	reader := newStdioLineReader(stdout)
	stop := func() {
		reader.close()
		_ = stdin.Close()
		cancel()
		_ = proc.Wait()
	}
	writeLine := func(payload []byte) error {
		_, werr := stdin.Write(append(payload, '\n'))
		return werr
	}
	failWith := func(prefix string, rerr error) (string, string, int) {
		stop()
		if errors.Is(rerr, errProbeTimeout) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			if prefix != "" {
				return "fail", prefix + ": timeout", 0
			}
			return "fail", "timeout", 0
		}
		if s := strings.TrimSpace(errBuf.String()); s != "" {
			return "fail", firstLine(s), 0
		}
		if prefix != "" {
			return "fail", prefix + ": " + rerr.Error(), 0
		}
		return "fail", rerr.Error(), 0
	}

	if err := writeLine(rpcPayload(1, "initialize", initializeParams())); err != nil {
		return failWith("initialize", err)
	}
	initEnv, rerr := readRPCResponse(reader, "1", 5*time.Second)
	if rerr != nil {
		return failWith("initialize", rerr)
	}
	if initEnv.Error != nil {
		stop()
		return "fail", "initialize: " + rpcErrorText(initEnv), 0
	}
	if initEnv.Result == nil {
		stop()
		return "fail", "initialize: missing result", 0
	}
	label := serverLabel(initEnv.Result)

	if err := writeLine(rpcPayload(nil, "notifications/initialized", nil)); err != nil {
		return failWith("initialized notification", err)
	}
	if err := writeLine(rpcPayload(2, "tools/list", map[string]any{})); err != nil {
		return failWith("tools/list", err)
	}
	listEnv, rerr := readRPCResponse(reader, "2", 5*time.Second)
	if rerr != nil {
		return failWith("tools/list", rerr)
	}
	if listEnv.Error != nil {
		stop()
		return "fail", "tools/list: " + rpcErrorText(listEnv), 0
	}
	if listEnv.Result == nil {
		stop()
		return "fail", "tools/list: missing result", 0
	}
	tools := toolCount(listEnv.Result)
	names, schemaBytes, fps := toolSchemaStats(listEnv.Result)
	if namesOut != nil {
		*namesOut = names
	}
	if schemaOut != nil {
		*schemaOut = schemaBytes
	}
	if fpsOut != nil {
		*fpsOut = fps
	}
	stop()

	msg := fmt.Sprintf("%d tools", tools)
	if label != "" {
		msg += " · " + label
	}
	return "ok", msg, tools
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
	Status           string // "ok", "fail", "auth", or "" when there is nothing to probe
	Message          string
	Tools            int
	ToolNames        []string          // names from tools/list on a successful probe
	ToolSchemaBytes  int               // serialized bytes of tools/list definitions
	ToolFingerprints map[string]string // tool name -> sha256 of its definition
	LatencyMS        int64             // end-to-end probe latency
	ProtocolVersion  string            // negotiated protocol revision
	Capabilities     map[string]any    // server/discover capabilities
	Extensions       []string          // declared extension ids (skills, ui, tasks, ...)
	Instructions     string            // server-provided usage instructions
	RemoteSkills     []RemoteSkill     // metadata from skills/list
}

// EstimatedTokens is a conservative ~4 bytes/token estimate for the tool
// definitions a client would load upfront from this probe.
func (r ProbeResult) EstimatedTokens() int {
	if r.ToolSchemaBytes <= 0 {
		return 0
	}
	return (r.ToolSchemaBytes + 3) / 4
}

// ProbeServerDetailed runs the health probe for a server copy WITHOUT
// mutating the snapshot, so it is safe from a background tea.Cmd goroutine.
func ProbeServerDetailed(m config.MCPServer) ProbeResult {
	return ProbeServerDetailedWith(m, system.Real())
}

// ProbeServerDetailedWith is ProbeServerDetailed with injected host services
// for deterministic tests (fake HTTP server, fake command runner, fake env).
func ProbeServerDetailedWith(m config.MCPServer, sys system.System) ProbeResult {
	realSys := system.Real()
	if sys.HTTP == nil {
		sys.HTTP = realSys.HTTP
	}
	if sys.Commands == nil {
		sys.Commands = realSys.Commands
	}
	if sys.Env == nil {
		sys.Env = realSys.Env
	}
	if sys.Clock == nil {
		sys.Clock = realSys.Clock
	}
	start := sys.Clock.Now()
	var data probeData
	if m.URL != "" {
		if md, ok := healthCheckRemoteModern(sys, m.URL, m.Headers); ok {
			data = md
		} else {
			status, msg, tools := healthCheckRemoteLegacy(sys, m.URL, m.Headers, &data.names, &data.schemaBytes, &data.fps)
			data.status, data.msg, data.tools = status, msg, tools
			data.protocol = "legacy"
		}
	} else {
		if md, ok := healthCheckStdioModern(sys, m.Command, m.Args, m.Env); ok {
			data = md
		} else {
			status, msg, tools := healthCheckStdioLegacy(sys, m.Command, m.Args, m.Env, &data.names, &data.schemaBytes, &data.fps)
			data.status, data.msg, data.tools = status, msg, tools
			data.protocol = "legacy"
		}
	}
	return ProbeResult{
		Status: data.status, Message: data.msg, Tools: data.tools, ToolNames: data.names,
		ToolSchemaBytes: data.schemaBytes, ToolFingerprints: data.fps,
		LatencyMS: sys.Clock.Now().Sub(start).Milliseconds(), ProtocolVersion: data.protocol,
		Capabilities: data.caps, Extensions: data.extensions, Instructions: data.instructions,
		RemoteSkills: data.remoteSkills,
	}
}

// ProbeServer keeps the original two-value API for the TUI and older callers.
func ProbeServer(m config.MCPServer) (string, string) {
	r := ProbeServerDetailed(m)
	return r.Status, r.Message
}

// SetHealthResult records a probe result plus its tools/list count for
// one exact server identity (scope + source path + name).
func (s *Scanner) SetHealthResult(server config.MCPServer, h, msg string, tools int) {
	s.SetHealthResultNames(server, h, msg, tools, nil)
}

// SetHealthResultNames records a probe result including the discovered
// tools/list names for one exact server identity.
func (s *Scanner) SetHealthResultNames(server config.MCPServer, h, msg string, tools int, names []string) {
	s.SetHealthResultDetailed(server, h, msg, tools, names, 0, nil, 0)
}

// SetHealthResultDetailed records a probe result including tool names,
// definition bytes, fingerprints, and latency for one exact server identity.
func (s *Scanner) SetHealthResultDetailed(server config.MCPServer, h, msg string, tools int, names []string, schemaBytes int, fingerprints map[string]string, latencyMS int64) {
	s.SetProbeResult(server, ProbeResult{Status: h, Message: msg, Tools: tools, ToolNames: names,
		ToolSchemaBytes: schemaBytes, ToolFingerprints: fingerprints, LatencyMS: latencyMS})
}

// SetProbeResult stores the full probe result (including protocol,
// capabilities, extensions, instructions, and remote skill metadata).
func (s *Scanner) SetProbeResult(server config.MCPServer, res ProbeResult) {
	if s.health == nil {
		s.health = map[string]healthState{}
	}
	key := server.Key()
	names := append([]string(nil), res.ToolNames...)
	if names != nil {
		sort.Strings(names)
	}
	var fpsCopy map[string]string
	if res.ToolFingerprints != nil {
		fpsCopy = make(map[string]string, len(res.ToolFingerprints))
		for k, v := range res.ToolFingerprints {
			fpsCopy[k] = v
		}
	}
	caps := map[string]any(nil)
	if res.Capabilities != nil {
		caps = make(map[string]any, len(res.Capabilities))
		for k, v := range res.Capabilities {
			caps[k] = v
		}
	}
	s.health[key] = healthState{status: res.Status, msg: res.Message, tools: res.Tools, toolNames: names,
		schemaBytes: res.ToolSchemaBytes, fingerprints: fpsCopy, latencyMS: res.LatencyMS,
		protocol: res.ProtocolVersion, capabilities: caps, extensions: append([]string(nil), res.Extensions...),
		instructions: res.Instructions, remoteSkills: append([]RemoteSkill(nil), res.RemoteSkills...), checked: time.Now()}
	s.bumpRev()
	for i := range s.snap.MCPServers {
		m := &s.snap.MCPServers[i]
		if m.Key() == key {
			m.Health, m.HealthMsg = res.Status, res.Message
		}
	}
	for ti := range s.snap.Tools {
		for mi := range s.snap.Tools[ti].MCPServers {
			m := &s.snap.Tools[ti].MCPServers[mi]
			if m.Key() == key {
				m.Health, m.HealthMsg = res.Status, res.Message
			}
		}
	}
}

// CachedProbe returns the remembered probe result for a server, or an
// empty result when it has not been probed yet. Used by the TUI Audit tab
// so health and tool-budget findings reflect in-session health checks
// without re-running commands on every render.
func (s *Scanner) CachedProbe(m config.MCPServer) ProbeResult {
	h, ok := s.health[m.Key()]
	if !ok || h.status == "" {
		return ProbeResult{}
	}
	var fps map[string]string
	if h.fingerprints != nil {
		fps = make(map[string]string, len(h.fingerprints))
		for k, v := range h.fingerprints {
			fps[k] = v
		}
	}
	var caps map[string]any
	if h.capabilities != nil {
		caps = make(map[string]any, len(h.capabilities))
		for k, v := range h.capabilities {
			caps[k] = v
		}
	}
	return ProbeResult{Status: h.status, Message: h.msg, Tools: h.tools, ToolNames: append([]string(nil), h.toolNames...),
		ToolSchemaBytes: h.schemaBytes, ToolFingerprints: fps, LatencyMS: h.latencyMS,
		ProtocolVersion: h.protocol, Capabilities: caps, Extensions: append([]string(nil), h.extensions...),
		Instructions: h.instructions, RemoteSkills: append([]RemoteSkill(nil), h.remoteSkills...)}
}

// CachedToolNames returns the tools/list names discovered for this exact
// server copy on the last successful probe.
func (s *Scanner) CachedToolNames(m config.MCPServer) []string {
	h, ok := s.health[m.Key()]
	if !ok {
		return nil
	}
	return append([]string(nil), h.toolNames...)
}

// KnownToolNames returns sorted, deduplicated tool names discovered for
// any probed copy of a server name across tools.
func (s *Scanner) KnownToolNames(serverName string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range s.snap.MCPServers {
		if m.Name != serverName {
			continue
		}
		for _, n := range s.CachedToolNames(m) {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

// ProbeConcurrent runs probe over servers with bounded workers, preserving
// input order. Shared by the TUI health-all action and audit --health.
func ProbeConcurrent(servers []config.MCPServer, workers int, probe func(config.MCPServer) ProbeResult) []ProbeResult {
	results := make([]ProbeResult, len(servers))
	if len(servers) == 0 || probe == nil {
		return results
	}
	if workers <= 0 {
		workers = 4
	}
	if workers > 16 {
		workers = 16
	}
	if workers > len(servers) {
		workers = len(servers)
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results[i] = probe(servers[i])
			}
		}()
	}
	for i := range servers {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return results
}

// ProbeServersConcurrent probes servers with bounded workers, preserving
// input order. Each server is copied; callers record results on the main
// thread via SetHealthResult.
func ProbeServersConcurrent(servers []config.MCPServer, workers int) []ProbeResult {
	return ProbeConcurrent(servers, workers, ProbeServerDetailed)
}

// SetHealthFor records a probe result for one exact server identity
// (scope + source path + name) in the global list and the per-tool copy,
// and remembers it across rescans. Main (Update) thread only.
func (s *Scanner) SetHealthFor(server config.MCPServer, h, msg string) {
	s.SetHealthResult(server, h, msg, 0)
}

// HealthCheckedAt returns when this exact server was last probed (zero if
// unknown).
func (s *Scanner) HealthCheckedAt(m config.MCPServer) time.Time {
	h, ok := s.health[m.Key()]
	if !ok {
		return time.Time{}
	}
	return h.checked
}

// SetHealth is the legacy tool+name entry point. It updates every
// matching definition (all scopes) and remembers each identity.
func (s *Scanner) SetHealth(tool, name, h, msg string) {
	if s.health == nil {
		s.health = map[string]healthState{}
	}
	for i := range s.snap.MCPServers {
		m := &s.snap.MCPServers[i]
		if m.Tool == tool && m.Name == name {
			m.Health, m.HealthMsg = h, msg
			s.health[m.Key()] = healthState{status: h, msg: msg}
		}
	}
	for ti := range s.snap.Tools {
		for mi := range s.snap.Tools[ti].MCPServers {
			m := &s.snap.Tools[ti].MCPServers[mi]
			if m.Tool == tool && m.Name == name {
				m.Health, m.HealthMsg = h, msg
				s.health[m.Key()] = healthState{status: h, msg: msg}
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
	s.SetHealthFor(m, h, msg)
	return h, msg
}

// CheckHealthAll probes each server sequentially (cheap, runs in background goroutine via tea.Cmd).
func (s *Scanner) CheckHealthAll() {
	for i := range s.snap.MCPServers {
		s.CheckHealth(i)
	}
}
