package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func resolveHistoryID(home, id string) (string, error) {
	if _, err := scanner.FindHistoryEntry(home, id); err == nil {
		return id, nil
	}
	entries, err := scanner.LoadHistory(home)
	if err != nil {
		return "", err
	}
	var matches []string
	for _, e := range entries {
		if strings.HasPrefix(e.ID, id) {
			matches = append(matches, e.ID)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("history id %q is ambiguous", id)
	}
	return "", fmt.Errorf("history entry %q not found", id)
}

func runHistory(args []string) int {
	home := config.UserHome()
	entries, err := scanner.LoadHistory(home)
	if err != nil {
		fmt.Fprintf(os.Stderr, "history: %v\n", err)
		return 1
	}
	jsonOut := hasArg("--json") || hasArg("-j")
	// `history show <id>` or `history <id>`
	for _, a := range args {
		if a == "--json" || a == "-j" || strings.HasPrefix(a, "-") {
			continue
		}
		if a == "show" {
			continue
		}
		if id, rerr := resolveHistoryID(home, a); rerr == nil {
			e, _ := scanner.FindHistoryEntry(home, id)
			if jsonOut {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				_ = enc.Encode(e)
				return 0
			}
			fmt.Printf("id:     %s\ntime:   %s\naction: %s\ndesc:   %s\n", e.ID, e.Time.Format("2006-01-02 15:04:05"), e.Action, e.Desc)
			for _, f := range e.Files {
				fmt.Printf("file:   %s (backup %s)\n", displayHomePath(f.Path), displayHomePath(f.Backup))
			}
			if e.Rename != nil {
				fmt.Printf("rename: %s/%s -> %s\n", displayHomePath(e.Rename.Dir), e.Rename.To, e.Rename.From)
			}
			if e.SnapshotDir != "" {
				fmt.Printf("snap:   %s\n", displayHomePath(e.SnapshotDir))
			}
			return 0
		}
	}
	if hasArg("show") {
		fmt.Fprintln(os.Stderr, "history show: missing entry id")
		return 1
	}
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(entries)
		return 0
	}
	if len(entries) == 0 {
		fmt.Println("no persistent history yet")
		return 0
	}
	for _, e := range entries {
		fmt.Printf("%-20s %s  %-8s %s\n", e.ID, e.Time.Format("2006-01-02 15:04:05"), e.Action, e.Desc)
	}
	return 0
}

func runRestore(id string) int {
	if id == "" {
		fmt.Fprintln(os.Stderr, "restore: missing history entry id (use toolkitbox history)")
		return 1
	}
	sc := scanner.New()
	resolved, err := resolveHistoryID(sc.Home(), id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "restore: %v\n", err)
		return 1
	}
	desc, err := sc.RestoreHistoryEntry(resolved, hasArg("--force"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "restore: %v\n", err)
		return 1
	}
	fmt.Printf("Restored %s: %s\n", resolved, desc)
	return 0
}

func runTrust(args []string) int {
	if len(args) > 0 && args[0] == "--trust" {
		args = args[1:]
	}
	home := config.UserHome()
	b, err := baseline.Load(home)
	if err != nil {
		fmt.Fprintf(os.Stderr, "trust: %v\n", err)
		return 1
	}
	if len(args) > 0 && args[0] == "approve" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "trust approve: missing server name or tool/server")
			return 1
		}
		key := b.FindServerKey(args[1])
		if key == "" {
			fmt.Fprintf(os.Stderr, "trust approve: server %q not found in baseline (run a health probe first)\n", args[1])
			return 1
		}
		if !b.ApproveTools(key) {
			fmt.Fprintf(os.Stderr, "trust approve: no tool fingerprints stored for %q yet\n", args[1])
			return 1
		}
		if err := baseline.Save(home, b); err != nil {
			fmt.Fprintf(os.Stderr, "trust approve: save: %v\n", err)
			return 1
		}
		fmt.Printf("Approved current tool definitions for %s\n", args[1])
		return 0
	}
	type row struct {
		Key      string   `json:"key"`
		Tool     string   `json:"tool"`
		Name     string   `json:"name"`
		Approved bool     `json:"approved"`
		Tools    int      `json:"tools"`
		Changes  []string `json:"pending_changes,omitempty"`
	}
	keys := make([]string, 0, len(b.Servers))
	for k := range b.Servers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var rows []row
	for _, key := range keys {
		st := b.Servers[key]
		tool, name := baseline.KeyIdentity(key)
		diff := b.ApprovedToolDiff(key, st.ToolFingerprints)
		rows = append(rows, row{Key: key, Tool: tool, Name: name, Approved: len(diff) == 0 && len(st.ApprovedTools) > 0, Tools: st.Tools, Changes: diff})
	}
	if hasArg("--json") || hasArg("-j") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rows)
		return 0
	}
	if len(rows) == 0 {
		fmt.Println("No baseline yet. Run toolkitbox audit --health or ctrl+h in the TUI.")
		return 0
	}
	for _, r := range rows {
		state := "approved"
		if len(r.Changes) > 0 {
			state = "CHANGED: " + strings.Join(r.Changes, ", ")
		} else if !r.Approved {
			state = "not approved"
		}
		fmt.Printf("%-10s %-24s %-3d tools  %s\n", r.Tool, r.Name, r.Tools, state)
	}
	return 0
}

var envRefRE = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

type doctorCheck struct {
	Severity string `json:"severity"` // ok | warn | error
	Message  string `json:"message"`
	Fix      string `json:"fix,omitempty"`
}

func runDoctorTool(tool string) int {
	sc := scanner.New()
	if err := sc.ScanAll(); err != nil {
		fmt.Fprintf(os.Stderr, "doctor: scan: %v\n", err)
		return 1
	}
	def := config.FindToolByName(tool)
	if def == nil {
		fmt.Fprintf(os.Stderr, "doctor: unknown tool %q\n", tool)
		return 1
	}
	home := config.UserHome()
	cfgPath := def.GetMCPServersPath(home)
	var checks []doctorCheck
	add := func(sev, msg, fix string) { checks = append(checks, doctorCheck{sev, msg, fix}) }
	if _, err := os.Stat(cfgPath); err != nil {
		add("warn", "config not found: "+displayHomePath(cfgPath), "start "+def.DisplayName+" once or create the config; canonical sync can create it")
	} else {
		add("ok", "config: "+displayHomePath(cfgPath), "")
	}
	scanErrs := 0
	for _, se := range sc.Errors() {
		if se.Tool == tool {
			scanErrs++
			msg := "scan error"
			if se.Err != nil {
				msg = se.Err.Error()
			}
			add("error", "parse/scan error in "+displayHomePath(se.Path)+": "+msg, "fix the JSON/TOML/YAML syntax or restore from ~/.toolkitbox/backups")
		}
	}
	servers := []config.MCPServer{}
	for _, m := range sc.MCPServers() {
		if m.Tool == tool {
			servers = append(servers, m)
		}
	}
	if len(servers) == 0 && scanErrs == 0 {
		add("warn", "no MCP servers configured for "+def.DisplayName, "add one in the TUI (n) or sync canonical.json")
	}
	b, _ := baseline.Load(home)
	for _, m := range servers {
		prefix := m.Name + " (" + m.Scope + "): "
		if !m.Enabled {
			add("warn", prefix+"disabled", "enable it with space in the TUI or check the tool's disabled list")
		}
		refs := map[string]bool{}
		for _, v := range []string{m.Command, m.URL} {
			for _, mm := range envRefRE.FindAllStringSubmatch(v, -1) {
				refs[mm[1]] = true
			}
		}
		for _, a := range m.Args {
			for _, mm := range envRefRE.FindAllStringSubmatch(a, -1) {
				refs[mm[1]] = true
			}
		}
		for _, mp := range []map[string]string{m.Env, m.Headers} {
			for _, v := range mp {
				for _, mm := range envRefRE.FindAllStringSubmatch(v, -1) {
					refs[mm[1]] = true
				}
			}
		}
		var missing []string
		for name := range refs {
			if _, ok := os.LookupEnv(name); !ok {
				missing = append(missing, name)
			}
		}
		sort.Strings(missing)
		if len(missing) > 0 {
			add("warn", prefix+"unset env var reference(s): "+strings.Join(missing, ", "), "export "+strings.Join(missing, " ")+" in the environment that launches "+def.DisplayName)
		}
		if m.Command != "" {
			if _, err := exec.LookPath(m.Command); err != nil {
				add("error", prefix+"command not found on PATH: "+m.Command, "install it or set the absolute command path")
			}
		}
		if strings.HasPrefix(strings.ToLower(m.URL), "http://") {
			add("warn", prefix+"remote URL uses plain HTTP", "prefer https:// or a localhost endpoint")
		}
		if b != nil {
			if st, ok := b.Servers[m.Key()]; ok {
				if st.ConsecutiveFail >= 2 {
					add("error", prefix+"health failed "+fmt.Sprintf("%d", st.ConsecutiveFail)+" consecutive checks", "run H in the TUI for details or inspect the server command/env")
				} else if st.LastGood.IsZero() {
					add("warn", prefix+"never probed successfully", "run H in the TUI or toolkitbox audit --health")
				}
			} else {
				add("warn", prefix+"not probed yet", "run H in the TUI or toolkitbox audit --health")
			}
		}
	}
	if hasArg("--json") || hasArg("-j") {
		payload := struct {
			Tool       string        `json:"tool"`
			Display    string        `json:"display"`
			ConfigPath string        `json:"config_path"`
			Servers    int           `json:"servers"`
			Checks     []doctorCheck `json:"checks"`
		}{tool, def.DisplayName, cfgPath, len(servers), checks}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
	} else {
		fmt.Printf("toolkitbox doctor: %s (%s)\n", def.DisplayName, def.Name)
		fmt.Printf("config: %s\nservers: %d\n\n", displayHomePath(cfgPath), len(servers))
		for _, c := range checks {
			fmt.Printf("[%-5s] %s\n", c.Severity, c.Message)
			if c.Fix != "" {
				fmt.Printf("        fix: %s\n", c.Fix)
			}
		}
	}
	for _, c := range checks {
		if c.Severity == "error" {
			return 1
		}
	}
	return 0
}

func runRegistry() int {
	if q := argValue("--registry-search"); q != "" || hasArg("--registry-search") {
		servers, err := scanner.SearchRegistry(q, 10)
		if err != nil {
			fmt.Fprintf(os.Stderr, "registry search: %v\n", err)
			return 1
		}
		if hasArg("--json") || hasArg("-j") {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(servers)
			return 0
		}
		for _, s := range servers {
			title := s.Title
			if title == "" {
				title = s.Description
			}
			fmt.Printf("%-45s %-10s %s\n", s.Name, s.Version, title)
		}
		return 0
	}
	name := argValue("--registry-install")
	if name == "" {
		fmt.Fprintln(os.Stderr, "registry install: missing server name")
		return 1
	}
	rs, err := scanner.FetchRegistryServer(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "registry install: %v\n", err)
		return 1
	}
	srv, err := scanner.RegistryToMCPServer(*rs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "registry install: %v\n", err)
		return 1
	}
	sc := scanner.New()
	if existing, _ := sc.CanonicalServer(srv.Name); existing != nil && !hasArg("--force") {
		fmt.Fprintf(os.Stderr, "registry install: canonical server %q already exists (use --force to replace)\n", srv.Name)
		return 1
	}
	if err := sc.SaveCanonicalServer(srv.Name, srv); err != nil {
		fmt.Fprintf(os.Stderr, "registry install: %v\n", err)
		return 1
	}
	preview := strings.TrimSpace(srv.Command + " " + strings.Join(srv.Args, " "))
	if srv.URL != "" {
		preview = srv.URL
	}
	if hasArg("--json") || hasArg("-j") {
		payload := struct {
			Registry string           `json:"registry_name"`
			Server   config.MCPServer `json:"server"`
			Message  string           `json:"message"`
		}{rs.Name, srv, "saved to canonical.json; preview with --sync-canonical --dry-run"}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
		return 0
	}
	fmt.Printf("Saved %s to canonical.json (not written to any client yet)\n", srv.Name)
	fmt.Printf("source:  %s@%s\ncommand: %s\n", rs.Name, rs.Version, preview)
	for k, v := range srv.Env {
		fmt.Printf("env:     %s=%s\n", k, v)
	}
	fmt.Println("next: toolkitbox --sync-canonical --dry-run --diff")
	return 0
}

func runStackApply() int {
	name := argValue("--stack-apply")
	if name == "" {
		fmt.Fprintln(os.Stderr, "stack apply: missing profile name")
		return 1
	}
	sc := scanner.New()
	if err := sc.ScanAll(); err != nil {
		fmt.Fprintf(os.Stderr, "stack apply: scan: %v\n", err)
		return 1
	}
	res, err := sc.ApplyStack(name, hasArg("--dry-run"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "stack apply: %v\n", err)
		return 1
	}
	if hasArg("--json") || hasArg("-j") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(res)
		return 0
	}
	mode := "applied"
	if res.DryRun {
		mode = "preview"
	}
	fmt.Printf("stack %s (%s)\n", res.Profile, mode)
	keys := make([]string, 0, len(res.MCP))
	for k := range res.MCP {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  mcp   %-10s %d change(s)\n", k, res.MCP[k])
	}
	for _, sk := range res.Skills {
		fmt.Printf("  skill %-10s %s %s\n", sk.Tool, sk.Action, sk.Skill)
	}
	for _, a := range res.AgentsEnabled {
		fmt.Printf("  agent %s enabled\n", a)
	}
	for _, n := range res.Notes {
		fmt.Printf("  note  %s\n", n)
	}
	return 0
}

func runSkillsOutdated() int {
	sc := scanner.New()
	items, err := sc.SkillsOutdated()
	if err != nil {
		fmt.Fprintf(os.Stderr, "skills outdated: %v\n", err)
		return 1
	}
	if hasArg("--json") || hasArg("-j") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(items)
		return 0
	}
	if len(items) == 0 {
		fmt.Println("canonical skills match the last sync lock")
		return 0
	}
	for _, it := range items {
		fmt.Printf("%-8s %-8s %s\n", it.Scope, it.State, it.Name)
	}
	fmt.Println("review changes, then run toolkitbox --sync-skills to refresh the lock")
	return 0
}
