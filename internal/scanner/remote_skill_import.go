package scanner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/system"
)

// RemoteSkillOrigin is written beside an imported skill so provenance stays
// explicit and auditable after later edits/syncs.
type RemoteSkillOrigin struct {
	Server       string   `json:"server"`
	Tool         string   `json:"tool"`
	SourcePath   string   `json:"sourcePath,omitempty"`
	URI          string   `json:"uri,omitempty"`
	ImportedAt   string   `json:"importedAt"`
	UpdatedAt    string   `json:"updatedAt,omitempty"`
	Digest       string   `json:"sha256,omitempty"`
	TrustLevel   string   `json:"trustLevel,omitempty"`
	TrustSignals []string `json:"trustSignals,omitempty"`
}

type remoteSession struct {
	server config.MCPServer
	// stdio state
	cmd   *exec.Cmd
	stdin interface {
		Write([]byte) (int, error)
		Close() error
	}
	reader *stdioLineReader
	cancel func()
	nextID int
}

func openRemoteSession(server config.MCPServer) (*remoteSession, error) {
	rs := &remoteSession{server: server, nextID: 1}
	if server.URL != "" {
		return rs, nil
	}
	if server.Command == "" {
		return nil, errors.New("server has no command or URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	cmd := exec.CommandContext(ctx, server.Command, server.Args...)
	if len(server.Env) > 0 {
		full := os.Environ()
		for k, v := range server.Env {
			full = append(full, k+"="+v)
		}
		cmd.Env = full
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	rs.cmd = cmd
	rs.stdin = stdin
	rs.reader = newStdioLineReader(stdout)
	rs.cancel = cancel
	return rs, nil
}

func (rs *remoteSession) close() {
	if rs.reader != nil {
		rs.reader.close()
	}
	if rs.stdin != nil {
		_ = rs.stdin.Close()
	}
	if rs.cancel != nil {
		rs.cancel()
	}
	if rs.cmd != nil {
		_ = rs.cmd.Wait()
	}
}

func (rs *remoteSession) call(method string, params map[string]any, timeout time.Duration) (map[string]any, error) {
	id := rs.nextID
	rs.nextID++
	if rs.server.URL != "" {
		resp, body, err := modernPost(system.Real(), rs.server.URL, rs.server.Headers, method, id, params, timeout)
		if err != nil {
			return nil, err
		}
		if isAuthChallenge(resp) {
			return nil, errors.New("OAuth authorization required")
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		env, ok := parseRPCJSON(string(body))
		if !ok {
			return nil, errors.New("non-JSON-RPC response")
		}
		if env.Error != nil {
			return nil, errors.New(rpcErrorText(env))
		}
		return env.Result, nil
	}
	if _, err := rs.stdin.Write(append(modernRPC(id, method, params), '\n')); err != nil {
		return nil, err
	}
	env, err := readRPCResponse(rs.reader, fmt.Sprintf("%d", id), timeout)
	if err != nil {
		return nil, err
	}
	if env.Error != nil {
		return nil, errors.New(rpcErrorText(env))
	}
	return env.Result, nil
}

// FetchRemoteSkill reads one skill advertised over Skills over MCP. The
// caller must treat content as untrusted and only write it after an explicit
// user action. Read-only: no filesystem mutation happens here.
func FetchRemoteSkill(server config.MCPServer, name string) (content, uri string, err error) {
	if strings.TrimSpace(name) == "" {
		return "", "", errors.New("skill name is required")
	}
	rs, err := openRemoteSession(server)
	if err != nil {
		return "", "", err
	}
	defer rs.close()
	disc, err := rs.call("server/discover", modernParams(), 5*time.Second)
	if err != nil {
		return "", "", fmt.Errorf("discover: %w", err)
	}
	_, _, _, _, _, modern := parseDiscover(disc)
	if !modern {
		return "", "", errors.New("server does not support MCP 2026-07-28 discovery")
	}
	// Best-effort: some servers expose resource skills without flagging the
	// extension; let the skills/list and resource reads decide.
	list, err := rs.call("skills/list", modernParams(), 5*time.Second)
	if err == nil {
		for _, sk := range parseRemoteSkills(list) {
			if sk.Name == name {
				uri = sk.URI
				break
			}
		}
	}
	var candidates []string
	if uri != "" {
		candidates = append(candidates, uri)
		if !strings.HasSuffix(uri, "SKILL.md") {
			candidates = append(candidates, strings.TrimSuffix(uri, "/")+"/SKILL.md")
		}
	}
	candidates = append(candidates, "skill://"+name+"/SKILL.md", "skill://"+name)
	seen := map[string]bool{}
	for _, cand := range candidates {
		if cand == "" || seen[cand] {
			continue
		}
		seen[cand] = true
		res, rerr := rs.call("resources/read", map[string]any{"uri": cand}, 5*time.Second)
		if rerr != nil {
			continue
		}
		if text := extractRemoteSkillText(res); text != "" {
			return text, cand, nil
		}
	}
	if res, gerr := rs.call("skills/get", map[string]any{"name": name, "uri": uri}, 5*time.Second); gerr == nil {
		if text := extractRemoteSkillText(res); text != "" {
			return text, uri, nil
		}
	}
	return "", "", fmt.Errorf("skill %q content not found (tried resources/read and skills/get)", name)
}

func extractRemoteSkillText(result map[string]any) string {
	if result == nil {
		return ""
	}
	pick := func(m map[string]any) string {
		if s, ok := m["text"].(string); ok && s != "" {
			return s
		}
		if s, ok := m["content"].(string); ok && s != "" {
			return s
		}
		return ""
	}
	if s := pick(result); s != "" {
		return s
	}
	if arr, ok := result["contents"].([]any); ok {
		fallback := ""
		for _, item := range arr {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			txt := pick(m)
			if txt == "" {
				continue
			}
			uri, _ := m["uri"].(string)
			mime, _ := m["mimeType"].(string)
			if strings.HasSuffix(strings.ToLower(uri), "skill.md") || strings.Contains(strings.ToLower(mime), "markdown") {
				return txt
			}
			if fallback == "" {
				fallback = txt
			}
		}
		if fallback != "" {
			return fallback
		}
	}
	if files, ok := result["files"].([]any); ok {
		for _, item := range files {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			fn, _ := m["name"].(string)
			if fn == "" {
				fn, _ = m["path"].(string)
			}
			if strings.HasSuffix(strings.ToLower(fn), "skill.md") {
				if txt := pick(m); txt != "" {
					return txt
				}
			}
		}
	}
	return ""
}

// SaveRemoteSkill writes fetched content into the canonical skills source
// with an origin sidecar. Existing canonical skills are never overwritten.
func SaveRemoteSkill(home, projectRoot string, server config.MCPServer, name, content, uri string, project, force bool) (string, error) {
	safe := strings.TrimSpace(name)
	if safe == "" || strings.ContainsAny(safe, `/\`) || safe == "." || safe == ".." || strings.HasPrefix(safe, ".") {
		return "", fmt.Errorf("invalid skill name %q", name)
	}
	if strings.TrimSpace(content) == "" {
		return "", errors.New("refusing to write empty skill content")
	}
	root := filepath.Join(home, ".toolkitbox", "skills")
	if project {
		if projectRoot == "" {
			projectRoot = config.FindProjectRoot("")
		}
		if projectRoot == "" {
			return "", errors.New("no project root detected (run inside a git repository)")
		}
		root = filepath.Join(projectRoot, ".toolkitbox", "skills")
	}
	dir := filepath.Join(root, safe)
	skillFile := filepath.Join(dir, skillFileOn)
	if _, err := os.Stat(skillFile); err == nil && !force {
		return "", fmt.Errorf("canonical skill %q already exists at %s (pass --force to overwrite)", safe, dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	tmp := skillFile + ".tk-import"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, skillFile); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	trust := AnalyzeSkillTrust(content)
	var signals []string
	for _, f := range trust.Findings {
		signals = append(signals, f.Severity+":"+f.Category+":"+f.Message)
	}
	origin := RemoteSkillOrigin{
		Server: server.Name, Tool: server.Tool, SourcePath: server.SourcePath, URI: uri,
		ImportedAt:   time.Now().UTC().Format(time.RFC3339),
		Digest:       trust.Digest,
		TrustLevel:   trust.Level,
		TrustSignals: signals,
	}
	raw, _ := json.MarshalIndent(origin, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, ".toolkitbox-origin.json"), append(raw, '\n'), 0o644)
	ClearRemoteSkillCheckResult(home)
	return dir, nil
}
