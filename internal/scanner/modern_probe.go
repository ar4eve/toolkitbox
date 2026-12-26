package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

const mcpModernProtocol = "2026-07-28"

// RemoteSkill is a skill advertised by a server through the official
// io.modelcontextprotocol/skills extension. It is discovery metadata only:
// toolkitbox never auto-imports or activates remote skills.
type RemoteSkill struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	URI         string `json:"uri,omitempty"`
	Digest      string `json:"digest,omitempty"`
	Resources   int    `json:"resources,omitempty"`
}

type probeData struct {
	status       string
	msg          string
	tools        int
	names        []string
	schemaBytes  int
	fps          map[string]string
	protocol     string
	caps         map[string]any
	extensions   []string
	instructions string
	remoteSkills []RemoteSkill
}

func modernMeta() map[string]any {
	return map[string]any{
		"io.modelcontextprotocol/protocolVersion": mcpModernProtocol,
		"io.modelcontextprotocol/clientInfo": map[string]any{
			"name":    "toolkitbox",
			"version": "1.0",
		},
		"io.modelcontextprotocol/clientCapabilities": map[string]any{},
	}
}

func modernParams() map[string]any {
	return map[string]any{"_meta": modernMeta()}
}

func modernRPC(id any, method string, params map[string]any) []byte {
	if params == nil {
		params = map[string]any{}
	}
	if _, ok := params["_meta"]; !ok {
		params["_meta"] = modernMeta()
	}
	msg := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if id != nil {
		msg["id"] = id
	}
	b, _ := json.Marshal(msg)
	return b
}

func modernPost(url string, headers map[string]string, method string, id any, params map[string]any, timeout time.Duration) (*http.Response, []byte, error) {
	ctxReq, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctxReq, "POST", url, bytes.NewReader(modernRPC(id, method, params)))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", mcpModernProtocol)
	req.Header.Set("Mcp-Method", method)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 524288))
	_ = resp.Body.Close()
	return resp, body, nil
}

// parseDiscover extracts the 2026-07-28 discovery result. A legacy
// initialize response carries protocolVersion and no supportedVersions, so it
// is reported as not-modern and the caller retries the legacy handshake.
func parseDiscover(result map[string]any) (protocol string, caps map[string]any, exts []string, instructions, label string, modern bool) {
	_, hasSV := result["supportedVersions"]
	_, hasResultType := result["resultType"]
	if !hasSV && !hasResultType {
		// Legacy initialize responses have protocolVersion + serverInfo
		// and no supportedVersions; naive legacy stubs may omit
		// protocolVersion too. Require a modern marker.
		return "", nil, nil, "", "", false
	}
	caps, _ = result["capabilities"].(map[string]any)
	protocol = mcpModernProtocol
	if versions, ok := result["supportedVersions"].([]any); ok && len(versions) > 0 {
		found := ""
		for _, v := range versions {
			if s, ok := v.(string); ok {
				if found == "" {
					found = s
				}
				if s == mcpModernProtocol {
					found = s
					break
				}
			}
		}
		if found != "" {
			protocol = found
		}
	}
	if caps != nil {
		if extsObj, ok := caps["extensions"].(map[string]any); ok {
			for k := range extsObj {
				exts = append(exts, k)
			}
		}
		if arr, ok := caps["extensions"].([]any); ok {
			for _, v := range arr {
				if s, ok := v.(string); ok {
					exts = append(exts, s)
				}
			}
		}
		if exp, ok := caps["experimental"].(map[string]any); ok {
			for k := range exp {
				exts = append(exts, k)
			}
		}
	}
	sort.Strings(exts)
	if s, ok := result["instructions"].(string); ok {
		instructions = s
	}
	label = modernServerLabel(result)
	return protocol, caps, exts, instructions, label, true
}

func modernServerLabel(result map[string]any) string {
	var info map[string]any
	if si, ok := result["serverInfo"].(map[string]any); ok {
		info = si
	} else if meta, ok := result["_meta"].(map[string]any); ok {
		if si, ok := meta["io.modelcontextprotocol/serverInfo"].(map[string]any); ok {
			info = si
		} else if si, ok := meta["serverInfo"].(map[string]any); ok {
			info = si
		}
	}
	if info == nil {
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

func hasSkillsExtension(exts []string) bool {
	for _, e := range exts {
		if strings.Contains(strings.ToLower(e), "skills") {
			return true
		}
	}
	return false
}

func parseRemoteSkills(result map[string]any) []RemoteSkill {
	var raw []any
	if arr, ok := result["skills"].([]any); ok {
		raw = arr
	} else if obj, ok := result["skills"].(map[string]any); ok {
		for name, v := range obj {
			if m, ok := v.(map[string]any); ok {
				cp := map[string]any{}
				for k, vv := range m {
					cp[k] = vv
				}
				if _, ok := cp["name"]; !ok {
					cp["name"] = name
				}
				raw = append(raw, cp)
			}
		}
	}
	out := make([]RemoteSkill, 0, len(raw))
	for _, v := range raw {
		m, ok := v.(map[string]any)
		if !ok {
			continue
		}
		rs := RemoteSkill{}
		if fm, ok := m["frontmatter"].(map[string]any); ok {
			rs.Name, _ = fm["name"].(string)
			rs.Description, _ = fm["description"].(string)
		}
		if rs.Name == "" {
			rs.Name, _ = m["name"].(string)
		}
		if rs.Description == "" {
			rs.Description, _ = m["description"].(string)
		}
		rs.URI, _ = m["uri"].(string)
		if rs.URI == "" {
			rs.URI, _ = m["id"].(string)
		}
		rs.Digest, _ = m["digest"].(string)
		if rs.Digest == "" {
			rs.Digest, _ = m["sha256"].(string)
		}
		switch files := m["files"].(type) {
		case []any:
			rs.Resources = len(files)
		case []string:
			rs.Resources = len(files)
		case float64:
			rs.Resources = int(files)
		}
		if n, ok := m["resourceCount"].(float64); ok {
			rs.Resources = int(n)
		}
		if rs.Name == "" {
			continue
		}
		out = append(out, rs)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// healthCheckRemoteModern tries the stateless 2026-07-28 flow. The boolean
// reports whether the modern flow produced a terminal result; false means the
// caller should fall back to the legacy initialize handshake.
func healthCheckRemoteModern(url string, headers map[string]string) (probeData, bool) {
	var out probeData
	resp, body, err := modernPost(url, headers, "server/discover", 1, modernParams(), 6*time.Second)
	if err != nil {
		return out, false
	}
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed:
		return out, false
	case isAuthChallenge(resp):
		out.status = "auth"
		out.msg = "OAuth authorization required - toolkitbox cannot complete browser sign-in"
		return out, true
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return out, false
	}
	env, ok := parseRPCJSON(string(body))
	if !ok || env.Error != nil || env.Result == nil {
		return out, false
	}
	resultObj := env.Result
	protocol, caps, exts, instructions, label, modern := parseDiscover(resultObj)
	if !modern {
		return out, false
	}
	out.protocol = protocol
	out.caps = caps
	out.extensions = exts
	out.instructions = instructions

	listResp, listBody, lerr := modernPost(url, headers, "tools/list", 2, modernParams(), 6*time.Second)
	if lerr != nil {
		out.status, out.msg = "fail", "tools/list: "+firstLine(lerr.Error())
		return out, true
	}
	if isAuthChallenge(listResp) {
		out.status = "auth"
		out.msg = "OAuth authorization required - toolkitbox cannot complete browser sign-in"
		return out, true
	}
	if listResp.StatusCode < 200 || listResp.StatusCode >= 300 {
		return out, false
	}
	listEnv, ok := parseRPCJSON(string(listBody))
	if !ok || listEnv.Error != nil || listEnv.Result == nil {
		return out, false
	}
	out.tools = toolCount(listEnv.Result)
	out.names, out.schemaBytes, out.fps = toolSchemaStats(listEnv.Result)
	if hasSkillsExtension(exts) {
		if sr, sb, serr := modernPost(url, headers, "skills/list", 3, modernParams(), 4*time.Second); serr == nil && sr.StatusCode >= 200 && sr.StatusCode < 300 {
			if senv, ok := parseRPCJSON(string(sb)); ok && senv.Error == nil && senv.Result != nil {
				out.remoteSkills = parseRemoteSkills(senv.Result)
			}
		}
	}
	out.status = "ok"
	out.msg = fmt.Sprintf("%d tools", out.tools)
	if label != "" {
		out.msg += " · " + label
	}
	if len(out.extensions) > 0 {
		out.msg += " · " + strings.Join(out.extensions, ",")
	}
	return out, true
}

func healthCheckStdioModern(cmd string, args []string, env map[string]string) (probeData, bool) {
	var out probeData
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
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
		cancel()
		return out, false
	}
	stdout, err := hsCmd.StdoutPipe()
	if err != nil {
		cancel()
		return out, false
	}
	var errBuf bytes.Buffer
	hsCmd.Stderr = &errBuf
	if err := hsCmd.Start(); err != nil {
		cancel()
		return out, false
	}
	reader := newStdioLineReader(stdout)
	stop := func() {
		reader.close()
		_ = stdin.Close()
		cancel()
		_ = hsCmd.Wait()
	}
	writeLine := func(payload []byte) error {
		_, werr := stdin.Write(append(payload, '\n'))
		return werr
	}
	if err := writeLine(modernRPC(1, "server/discover", modernParams())); err != nil {
		stop()
		return out, false
	}
	initEnv, rerr := readRPCResponse(reader, "1", 5*time.Second)
	if rerr != nil || initEnv == nil || initEnv.Error != nil || initEnv.Result == nil {
		stop()
		return out, false
	}
	resultObj := initEnv.Result
	protocol, caps, exts, instructions, label, modern := parseDiscover(resultObj)
	if !modern {
		stop()
		return out, false
	}
	out.protocol, out.caps, out.extensions, out.instructions = protocol, caps, exts, instructions
	if err := writeLine(modernRPC(2, "tools/list", modernParams())); err != nil {
		stop()
		return out, false
	}
	listEnv, rerr := readRPCResponse(reader, "2", 5*time.Second)
	if rerr != nil || listEnv == nil || listEnv.Error != nil || listEnv.Result == nil {
		stop()
		return out, false
	}
	out.tools = toolCount(listEnv.Result)
	out.names, out.schemaBytes, out.fps = toolSchemaStats(listEnv.Result)
	if hasSkillsExtension(exts) {
		if werr := writeLine(modernRPC(3, "skills/list", modernParams())); werr == nil {
			if senv, serr := readRPCResponse(reader, "3", 3*time.Second); serr == nil && senv != nil && senv.Error == nil && senv.Result != nil {
				out.remoteSkills = parseRemoteSkills(senv.Result)
			}
		}
	}
	stop()
	out.status = "ok"
	out.msg = fmt.Sprintf("%d tools", out.tools)
	if label != "" {
		out.msg += " · " + label
	}
	if len(out.extensions) > 0 {
		out.msg += " · " + strings.Join(out.extensions, ",")
	}
	return out, true
}
