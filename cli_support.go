package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/audit"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/secrets"
)

type supportBundle struct {
	SchemaVersion int                    `json:"schema_version"`
	GeneratedAt   string                 `json:"generated_at"`
	Version       string                 `json:"version"`
	OS            string                 `json:"os"`
	Arch          string                 `json:"arch"`
	GoVersion     string                 `json:"go_version"`
	Counts        supportCounts          `json:"counts"`
	Tools         []supportTool          `json:"tools"`
	Servers       []supportServer        `json:"servers"`
	Errors        []supportError         `json:"errors"`
	Audit         audit.Report           `json:"audit"`
	Companions    []scanner.CompanionCLI `json:"companions,omitempty"`
}

type supportCounts struct {
	Tools      int `json:"tools"`
	Installed  int `json:"installed"`
	MCPServers int `json:"mcp_servers"`
	Skills     int `json:"skills"`
	Agents     int `json:"agents"`
	Errors     int `json:"errors"`
	Findings   int `json:"findings"`
}

type supportTool struct {
	Name       string `json:"name"`
	Installed  bool   `json:"installed"`
	Format     string `json:"format"`
	MCPServers int    `json:"mcp_servers"`
	Skills     int    `json:"skills"`
	Agents     int    `json:"agents"`
}

type supportServer struct {
	Tool       string   `json:"tool"`
	Name       string   `json:"name"`
	Scope      string   `json:"scope,omitempty"`
	SourcePath string   `json:"source_path,omitempty"`
	Command    string   `json:"command,omitempty"`
	Args       []string `json:"args,omitempty"`
	URL        string   `json:"url,omitempty"`
	EnvKeys    []string `json:"env_keys,omitempty"`
	HeaderKeys []string `json:"header_keys,omitempty"`
	ToolFilter []string `json:"tool_filter,omitempty"`
	Enabled    bool     `json:"enabled"`
	Drift      bool     `json:"drift"`
}

type supportError struct {
	Tool    string `json:"tool"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

func supportUsage() {
	fmt.Fprintln(os.Stderr, `usage:
  toolkitbox support-bundle [--out PATH]
      Write a redacted JSON diagnostic report (no secret values) for bug reports`)
}

func redactHomePath(path, home string) string {
	if path == "" {
		return ""
	}
	if home == "" {
		return path
	}
	if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return filepath.ToSlash(filepath.Join("~", rel))
	}
	return path
}

func sortedKeys(m map[string]string) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func buildSupportBundle() (supportBundle, error) {
	home := config.UserHome()
	sc := scanner.NewWithHome(home)
	if err := sc.ScanAll(); err != nil {
		return supportBundle{}, err
	}
	snap := sc.Snapshot()
	report := audit.Build(snap, audit.Options{Home: home, ProjectRoot: sc.ProjectRoot()})
	b := supportBundle{
		SchemaVersion: 1,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Version:       version,
		OS:            runtime.GOOS,
		Arch:          runtime.GOARCH,
		GoVersion:     runtime.Version(),
		Tools:         make([]supportTool, 0, len(snap.Tools)),
		Servers:       make([]supportServer, 0, len(snap.MCPServers)),
		Errors:        make([]supportError, 0, len(snap.Errors)),
		Audit:         report,
		Companions:    scanner.DetectCompanions(),
	}
	for _, t := range snap.Tools {
		format := ""
		if def := config.FindToolByName(t.Name); def != nil {
			format = string(def.Format)
		}
		b.Tools = append(b.Tools, supportTool{
			Name: t.Name, Installed: t.Installed, Format: format,
			MCPServers: len(t.MCPServers), Skills: len(t.Skills), Agents: len(t.Agents),
		})
		if t.Installed {
			b.Counts.Installed++
		}
	}
	for _, m := range snap.MCPServers {
		args := secrets.SanitizeArgs(m.Args)
		command := m.Command
		if command != "" {
			command = secrets.SanitizeArgs([]string{command})[0]
		}
		b.Servers = append(b.Servers, supportServer{
			Tool: m.Tool, Name: m.Name, Scope: m.Scope,
			SourcePath: redactHomePath(m.SourcePath, home),
			Command:    command, Args: args,
			URL:     secrets.SanitizeURL(m.URL),
			EnvKeys: sortedKeys(m.Env), HeaderKeys: sortedKeys(m.Headers),
			ToolFilter: append(append([]string(nil), m.Tools...), m.ExcludeTools...),
			Enabled:    m.Enabled, Drift: m.Drift,
		})
	}
	for _, e := range snap.Errors {
		msg := ""
		if e.Err != nil {
			msg = e.Err.Error()
		}
		b.Errors = append(b.Errors, supportError{
			Tool: e.Tool, Path: redactHomePath(e.Path, home), Message: msg,
		})
	}
	b.Counts.Tools = len(snap.Tools)
	b.Counts.MCPServers = len(snap.MCPServers)
	b.Counts.Skills = len(snap.Skills)
	b.Counts.Agents = len(snap.Agents)
	b.Counts.Errors = len(snap.Errors)
	b.Counts.Findings = len(report.Findings)
	return b, nil
}

func runSupportBundle(args []string) int {
	outPath := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--help" || a == "-h":
			supportUsage()
			return 0
		case a == "--out" || a == "-o":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "support-bundle: --out needs a path")
				return 2
			}
			i++
			outPath = args[i]
		case strings.HasPrefix(a, "--out="):
			outPath = strings.TrimPrefix(a, "--out=")
		default:
			fmt.Fprintf(os.Stderr, "support-bundle: unknown argument %s\n", a)
			return 2
		}
	}
	bundle, err := buildSupportBundle()
	if err != nil {
		fmt.Fprintf(os.Stderr, "support-bundle: %v\n", err)
		return 1
	}
	if outPath == "" {
		outPath = filepath.Join(config.ToolkitDir(config.UserHome()), "support",
			"toolkitbox-support-"+time.Now().Format("20060102-150405")+".json")
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			fmt.Fprintf(os.Stderr, "support-bundle: %v\n", err)
			return 1
		}
	}
	raw, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "support-bundle: %v\n", err)
		return 1
	}
	if err := os.WriteFile(outPath, append(raw, '\n'), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "support-bundle: %v\n", err)
		return 1
	}
	fmt.Printf("Wrote redacted support bundle: %s\n", outPath)
	fmt.Printf("Tools: %d (%d installed) · servers: %d · skills: %d · agents: %d · errors: %d · findings: %d\n",
		bundle.Counts.Tools, bundle.Counts.Installed, bundle.Counts.MCPServers, bundle.Counts.Skills,
		bundle.Counts.Agents, bundle.Counts.Errors, bundle.Counts.Findings)
	fmt.Println("Review it before sharing. Secret values are masked; env/header values are omitted and only key names are kept.")
	return 0
}
