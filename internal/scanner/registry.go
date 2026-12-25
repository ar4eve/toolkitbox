package scanner

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// RegistryBaseURL is the official MCP Registry API root (override in tests).
var RegistryBaseURL = "https://registry.modelcontextprotocol.io"

type RegistryPackage struct {
	RegistryType string `json:"registryType"`
	Identifier   string `json:"identifier"`
	Version      string `json:"version"`
	Transport    struct {
		Type string `json:"type"`
	} `json:"transport"`
	EnvironmentVariables []struct {
		Name       string `json:"name"`
		IsRequired bool   `json:"isRequired"`
		IsSecret   bool   `json:"isSecret"`
		Default    string `json:"default"`
	} `json:"environmentVariables"`
}

type RegistryRemote struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type RegistryServer struct {
	Name        string            `json:"name"`
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description,omitempty"`
	Version     string            `json:"version,omitempty"`
	Packages    []RegistryPackage `json:"packages,omitempty"`
	Remotes     []RegistryRemote  `json:"remotes,omitempty"`
}

type registryResponse struct {
	Servers []struct {
		Server RegistryServer `json:"server"`
	} `json:"servers"`
}

// SearchRegistry queries the official MCP Registry REST API.
func SearchRegistry(query string, limit int) ([]RegistryServer, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	q := strings.TrimSpace(query)
	if q != "" && len([]rune(q)) < 3 {
		return nil, fmt.Errorf("registry search needs at least 3 characters")
	}
	u := fmt.Sprintf("%s/v0.1/servers?version=latest&limit=%d", strings.TrimRight(RegistryBaseURL, "/"), limit)
	if q != "" {
		u += "&search=" + url.QueryEscape(q)
	}
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "toolkitbox/registry")
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("registry HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var out registryResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode registry: %w", err)
	}
	servers := make([]RegistryServer, 0, len(out.Servers))
	for _, s := range out.Servers {
		servers = append(servers, s.Server)
	}
	return servers, nil
}

// FetchRegistryServer finds an exact registry server name (latest version).
func FetchRegistryServer(name string) (*RegistryServer, error) {
	servers, err := SearchRegistry(name, 25)
	if err != nil {
		return nil, err
	}
	for i := range servers {
		if servers[i].Name == name {
			return &servers[i], nil
		}
	}
	for i := range servers {
		if strings.HasSuffix(servers[i].Name, "/"+name) {
			return &servers[i], nil
		}
	}
	return nil, fmt.Errorf("registry server %q not found", name)
}

func registryServerName(full string) string {
	name := full
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "registry-server"
	}
	return b.String()
}

// RegistryToMCPServer converts registry metadata into a pinned canonical
// server definition. Only npm and PyPI packages and remote URLs are accepted;
// container packages are skipped rather than running something unexpected.
func RegistryToMCPServer(rs RegistryServer) (config.MCPServer, error) {
	srv := config.MCPServer{Name: registryServerName(rs.Name), Enabled: true}
	for _, p := range rs.Packages {
		version := strings.TrimSpace(p.Version)
		if version == "" {
			version = strings.TrimSpace(rs.Version)
		}
		identifier := strings.TrimSpace(p.Identifier)
		if identifier == "" {
			continue
		}
		switch strings.ToLower(p.RegistryType) {
		case "npm":
			if version == "" {
				return srv, fmt.Errorf("registry server %s has no pinned npm version", rs.Name)
			}
			srv.Command = "npx"
			srv.Args = []string{"-y", identifier + "@" + version}
		case "pypi":
			if version == "" {
				return srv, fmt.Errorf("registry server %s has no pinned PyPI version", rs.Name)
			}
			srv.Command = "uvx"
			srv.Args = []string{identifier + "==" + version}
		default:
			continue
		}
		env := map[string]string{}
		for _, ev := range p.EnvironmentVariables {
			n := strings.TrimSpace(ev.Name)
			if n == "" {
				continue
			}
			if ev.Default != "" {
				env[n] = ev.Default
			} else if ev.IsRequired || ev.IsSecret {
				env[n] = "${" + n + "}"
			}
		}
		if len(env) > 0 {
			srv.Env = env
		}
		return srv, nil
	}
	for _, r := range rs.Remotes {
		if strings.TrimSpace(r.URL) != "" {
			srv.URL = strings.TrimSpace(r.URL)
			return srv, nil
		}
	}
	return srv, fmt.Errorf("registry server %s has no supported npm/pypi package or remote URL", rs.Name)
}
