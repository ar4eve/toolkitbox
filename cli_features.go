package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/baseline"
	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
	"github.com/ar4eve/toolkitbox/internal/settings"
)

func applyProjectDir() {
	dir := argValue("--project-dir")
	if dir == "" {
		return
	}
	if err := os.Chdir(dir); err != nil {
		fmt.Fprintf(os.Stderr, "--project-dir: %v\n", err)
		os.Exit(1)
	}
}

func warnSettings() {
	if _, err := settings.Load(config.UserHome()); err != nil {
		fmt.Fprintf(os.Stderr, "settings warning: %v (using defaults)\n", err)
	}
}

func effectiveSettings() (settings.Settings, string) {
	home := config.UserHome()
	st, err := settings.Load(home)
	source := "file"
	if err != nil {
		source = "defaults (config.json invalid: " + err.Error() + ")"
		st = settings.Settings{}
	} else if _, statErr := os.Stat(settings.Path(home)); statErr != nil {
		source = "defaults (no config.json)"
	}
	st = settings.Normalize(st)
	return st, source
}

func runValidateCanonical() int {
	sc := scanner.New()
	issues, err := sc.ValidateCanonical()
	if err != nil {
		fmt.Fprintf(os.Stderr, "canonical validate: %v\n", err)
		return 1
	}
	if len(issues) == 0 {
		fmt.Printf("canonical.json valid (%s) %s\n", sc.CanonicalScope(), sc.CanonicalPath())
		return 0
	}
	fmt.Fprintf(os.Stderr, "canonical.json has %d issue(s) (%s):\n", len(issues), sc.CanonicalPath())
	for _, issue := range issues {
		fmt.Fprintf(os.Stderr, "  - %s\n", issue)
	}
	return 1
}

type foundTool struct {
	Tool  string   `json:"tool"`
	Name  string   `json:"name"`
	Key   string   `json:"key"`
	Tools []string `json:"tools"`
}

func runFindTool(query string) int {
	home := config.UserHome()
	b, err := baseline.Load(home)
	if err != nil {
		fmt.Fprintf(os.Stderr, "find-tool: %v\n", err)
		return 1
	}
	q := strings.ToLower(strings.TrimSpace(query))
	keys := make([]string, 0, len(b.Servers))
	for k := range b.Servers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var found []foundTool
	for _, key := range keys {
		state := b.Servers[key]
		tool, name := baseline.KeyIdentity(key)
		var matches []string
		for _, tn := range state.ToolNames {
			if q == "" || strings.Contains(strings.ToLower(tn), q) {
				matches = append(matches, tn)
			}
		}
		if len(matches) > 0 {
			found = append(found, foundTool{Tool: tool, Name: name, Key: key, Tools: matches})
		}
	}
	if hasArg("--json") || hasArg("-j") {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(found)
		return 0
	}
	if len(b.Servers) == 0 {
		fmt.Println("No probed tool names yet. Run `toolkitbox audit --health` or press ctrl+h in the TUI first.")
		return 0
	}
	if len(found) == 0 {
		fmt.Printf("No tool names match %q. Probed servers: %d; run health checks again for fresh tool lists.\n", query, len(b.Servers))
		return 0
	}
	for _, f := range found {
		for _, tn := range f.Tools {
			fmt.Printf("%s/%s  %s\n", f.Tool, f.Name, tn)
		}
	}
	return 0
}

func runDoctor() int {
	if tool := argValue("--tool"); tool != "" {
		return runDoctorTool(tool)
	}
	home := config.UserHome()
	st, source := effectiveSettings()
	fmt.Printf("toolkitbox doctor\n\n")
	info := detectInstallSource()
	fmt.Printf("version:          %s\n", version)
	fmt.Printf("install source:   %s (%s)\n", info.Method, info.Exe)
	fmt.Printf("update:           %s\n", info.Update)
	fmt.Printf("home:             %s\n", home)
	fmt.Printf("settings file:    %s\n", settings.Path(home))
	fmt.Printf("settings source:  %s\n", source)
	theme := st.Theme
	if theme == "" {
		theme = "storm"
	}
	if env := os.Getenv("TOOLKITBOX_THEME"); env != "" {
		theme = env + " (env)"
	}
	fmt.Printf("theme:            %s\n", theme)
	follow := st.FollowBackground()
	if os.Getenv("TOOLKITBOX_FOLLOW_BG") == "0" {
		follow = false
	}
	fmt.Printf("follow_bg:        %v\n", follow)
	fmt.Printf("probe_workers:    %d\n", st.ProbeWorkers)
	fmt.Printf("backup_retention: %d (dir %s)\n", st.BackupRetention, config.BackupsDir(home))
	fmt.Printf("default_profile:  %s\n", st.DefaultProfile)
	sc := scanner.New()
	if st.DefaultProfile != "" && sc.ActiveProfileName() == "" {
		fmt.Printf("  (applies when canonical has no active_profile)\n")
	}
	skillPath := filepath.Join(sc.CanonicalSkillsDir(false), "toolkitbox", "SKILL.md")
	skillInstalled := false
	if _, err := os.Stat(skillPath); err == nil {
		skillInstalled = true
	}
	if skillInstalled {
		fmt.Printf("agent skill:      installed (%s)\n", skillPath)
	} else {
		fmt.Printf("agent skill:      not installed (run `toolkitbox agent setup --agent <tool>`)\n")
	}
	fmt.Printf("project root:     %s\n", sc.ProjectRoot())
	fmt.Printf("canonical scope:  %s\n", sc.CanonicalScope())
	fmt.Printf("canonical path:   %s\n", sc.CanonicalPath())
	if active := sc.ActiveProfileName(); active != "" {
		fmt.Printf("active profile:   %s\n", active)
	} else {
		fmt.Printf("active profile:   all servers\n")
	}
	profiles, _, err := sc.CanonicalProfiles()
	if err == nil {
		fmt.Printf("profiles:         %d\n", len(profiles))
	}
	issues, err := sc.ValidateCanonical()
	if err != nil {
		fmt.Printf("canonical check:  error: %v\n", err)
	} else if len(issues) == 0 {
		fmt.Printf("canonical check:  valid\n")
	} else {
		fmt.Printf("canonical check:  %d issue(s)\n", len(issues))
		for _, issue := range issues {
			fmt.Printf("  - %s\n", issue)
		}
	}
	if b, err := baseline.Load(home); err == nil {
		fmt.Printf("health baseline:  %d server(s), %d active regression(s)\n", len(b.Servers), len(b.Regressions))
	} else {
		fmt.Printf("health baseline:  error: %v\n", err)
	}
	if err := sc.ScanAll(); err == nil {
		installed := 0
		for _, t := range sc.Tools() {
			if t.Installed {
				installed++
			}
		}
		fmt.Printf("tools installed:  %d/%d\n", installed, len(sc.Tools()))
		fmt.Printf("mcp servers:      %d (%d enabled)\n", len(sc.MCPServers()), sc.EnabledMCPServers())
		fmt.Printf("skills/agents:    %d/%d\n", len(sc.Skills()), len(sc.Agents()))
		fmt.Printf("scan errors:      %d\n", len(sc.Errors()))
		if companions := scanner.DetectCompanions(); len(companions) > 0 {
			fmt.Printf("companions:       ")
			for i, c := range companions {
				if i > 0 {
					fmt.Printf("; ")
				}
				fmt.Printf("%s (%s)", c.Name, c.Purpose)
			}
			fmt.Println()
		} else {
			fmt.Printf("companions:       none detected (optional: mcporter, mcpm, mcpjungle, docker)\n")
		}
		next := ""
		switch {
		case installed == 0:
			next = "run `toolkitbox --demo` to explore safely; install an agent, then `toolkitbox agent setup --agent <tool>`"
		case len(sc.MCPServers()) == 0:
			next = "add an MCP server (n), import JSON (I), presets (N), or catalog search (K: MCP Registry, Docker, GitHub, skills.sh)"
		case len(sc.Errors()) > 0:
			next = "fix the scan errors in the Errors tab (5), or restore from ~/.toolkitbox/backups"
		case len(issues) > 0:
			next = "fix canonical issues with `toolkitbox canonical validate`"
		case !skillInstalled:
			next = "run `toolkitbox agent setup --agent <tool>` to install the bundled skill, or press B for skills.sh"
		case len(sc.Skills()) == 0:
			next = "browse skills with `toolkitbox` then press B, or sync canonical skills"
		default:
			next = "run `toolkitbox audit` for findings, or open the TUI and press ? for keys"
		}
		fmt.Printf("next step:        %s\n", next)
	}
	return 0
}

func runCheckProject() int {
	sc := scanner.New()
	if sc.ProjectRoot() == "" {
		fmt.Fprintln(os.Stderr, "check: no git repository root detected (run inside a repo or use --project-dir)")
		return 1
	}
	if sc.CanonicalScope() != "project" {
		fmt.Fprintln(os.Stderr, "check: no project canonical at <repo>/.toolkitbox/canonical.json (create with toolkitbox --export-canonical --project or C in the TUI)")
		return 1
	}
	if issues, err := sc.ValidateCanonical(); err != nil {
		fmt.Fprintf(os.Stderr, "check: %v\n", err)
		return 1
	} else if len(issues) > 0 {
		fmt.Fprintf(os.Stderr, "check: canonical.json has %d issue(s):\n", len(issues))
		for _, issue := range issues {
			fmt.Fprintf(os.Stderr, "  - %s\n", issue)
		}
		return 1
	}
	if err := sc.ScanAll(); err != nil {
		fmt.Fprintf(os.Stderr, "check scan: %v\n", err)
		return 1
	}
	res, err := sc.SyncCanonicalOptions(scanner.SyncOptions{DryRun: true})
	if err != nil {
		fmt.Fprintf(os.Stderr, "check sync: %v\n", err)
		return 1
	}
	total := 0
	for _, n := range res {
		total += n
	}
	if total > 0 {
		fmt.Fprintf(os.Stderr, "check: project configs drift from project canonical (%d change(s)):\n", total)
		changes := sc.LastSyncChanges()
		byTool := map[string][]scanner.SyncChange{}
		var tools []string
		for _, c := range changes {
			if _, ok := byTool[c.Tool]; !ok {
				tools = append(tools, c.Tool)
			}
			byTool[c.Tool] = append(byTool[c.Tool], c)
		}
		sort.Strings(tools)
		for _, tool := range tools {
			var parts []string
			for _, c := range byTool[tool] {
				mark := "+"
				switch c.Action {
				case "update":
					mark = "~"
				case "remove":
					mark = "-"
				}
				parts = append(parts, mark+c.Name)
			}
			fmt.Fprintf(os.Stderr, "  %-10s %s\n", tool, strings.Join(parts, " "))
		}
		for _, note := range sc.LastSyncNotes() {
			fmt.Fprintf(os.Stderr, "  note: %s\n", note)
		}
		return 1
	}
	fmt.Printf("project configs match project canonical (%s)\n", displayHomePath(sc.CanonicalPath()))
	return 0
}

func runSyncSkills() int {
	sc := scanner.New()
	opts := scanner.SyncSkillsOptions{
		DryRun:  hasArg("--dry-run"),
		Project: hasArg("--project"),
		Tools:   splitCSV(argValue("--tools")),
		Force:   hasArg("--force"),
	}
	changes, err := sc.SyncCanonicalSkills(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sync-skills: %v\n", err)
		return 1
	}
	scope := "global"
	if opts.Project {
		scope = "project"
	}
	counts := map[string]int{}
	for _, c := range changes {
		counts[c.Action]++
	}
	if hasArg("--json") || hasArg("-j") {
		payload := struct {
			Scope   string                    `json:"scope"`
			Source  string                    `json:"source"`
			DryRun  bool                      `json:"dry_run"`
			Counts  map[string]int            `json:"counts"`
			Changes []scanner.SkillLinkChange `json:"changes"`
		}{scope, displayHomePath(sc.CanonicalSkillsDir(opts.Project)), opts.DryRun, counts, changes}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
	} else {
		fmt.Printf("canonical skills (%s): %s\n", scope, displayHomePath(sc.CanonicalSkillsDir(opts.Project)))
		for _, c := range changes {
			tool := c.Tool
			if tool == "" {
				tool = "canonical"
			}
			line := fmt.Sprintf("%-10s %-12s %-18s %s", tool, c.Action, c.Skill, displayHomePath(c.Link))
			if c.Message != "" {
				line += "  (" + c.Message + ")"
			}
			fmt.Println(line)
		}
		if opts.DryRun {
			fmt.Printf("preview: %d link, %d relink, %d unlink, %d conflict(s), %d invalid\n",
				counts["link"], counts["relink"], counts["unlink"], counts["conflict"], counts["invalid"])
		} else {
			fmt.Printf("applied: %d link, %d relink, %d backup-link, %d unlink, %d conflict(s), %d unchanged\n",
				counts["link"], counts["relink"], counts["backup-link"], counts["unlink"], counts["conflict"], counts["ok"])
		}
	}
	if counts["conflict"] > 0 || counts["invalid"] > 0 {
		return 1
	}
	return 0
}

func displayHomePath(p string) string {
	home := config.UserHome()
	if home != "" && strings.HasPrefix(p, home+string(os.PathSeparator)) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// runImportRemoteSkill explicitly copies one Skills-over-MCP skill into the
// canonical skills source after fetching it over the server connection.
func runImportRemoteSkill(args []string) int {
	var pos []string
	toolFilter := ""
	if i := indexOfArg(args, "--tool"); i >= 0 && i+1 < len(args) {
		toolFilter = args[i+1]
	}
	skipNext := false
	for _, a := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if a == "--tool" {
			skipNext = true
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		pos = append(pos, a)
	}
	// args passed without the leading "import-remote" if called directly
	if len(pos) > 0 && pos[0] == "import-remote" {
		pos = pos[1:]
	}
	if len(pos) < 2 {
		fmt.Fprintln(os.Stderr, "usage: toolkitbox skills import-remote <server> <skill> [--tool <tool>] [--project] [--force] [--trust] [--dry-run] [--json]")
		return 2
	}
	serverName, skillName := pos[0], pos[1]
	sc := scanner.New()
	if err := sc.ScanAll(); err != nil {
		fmt.Fprintln(os.Stderr, "scan failed:", err)
		return 1
	}
	var match *config.MCPServer
	var choices []string
	for i := range sc.MCPServers() {
		m := sc.MCPServers()[i]
		if m.Name != serverName {
			continue
		}
		if toolFilter != "" && m.Tool != toolFilter {
			continue
		}
		choices = append(choices, m.Tool)
		if match == nil {
			cp := m
			match = &cp
		}
	}
	if match == nil {
		fmt.Fprintf(os.Stderr, "no MCP server %q found", serverName)
		if toolFilter != "" {
			fmt.Fprintf(os.Stderr, " in tool %q", toolFilter)
		}
		fmt.Fprintln(os.Stderr)
		return 1
	}
	if toolFilter == "" && len(choices) > 1 {
		fmt.Fprintf(os.Stderr, "server %q exists in multiple tools (%s); pass --tool <tool>\n", serverName, strings.Join(choices, ", "))
		return 2
	}
	content, uri, err := scanner.FetchRemoteSkill(*match, skillName)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fetch failed:", err)
		return 1
	}
	trust := scanner.AnalyzeSkillTrust(content)
	if !hasArg("--trust") {
		if hasArg("--json") {
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
				"server": serverName, "tool": match.Tool, "skill": skillName, "uri": uri,
				"written": false, "trust": trust,
			})
		} else {
			printRemoteSkillTrust(match.Tool, serverName, skillName, uri, trust)
			fmt.Fprintln(os.Stderr, "Nothing was written. Re-run with --trust to import this skill.")
		}
		if hasArg("--dry-run") {
			return 0
		}
		return 1
	}
	out, err := scanner.SaveRemoteSkill(sc.Home(), "", *match, skillName, content, uri, hasArg("--project"), hasArg("--force"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "save failed:", err)
		return 1
	}
	if hasArg("--json") {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
			"path": out, "server": serverName, "tool": match.Tool, "skill": skillName, "uri": uri,
			"written": true, "trust": trust,
		})
		return 0
	}
	printRemoteSkillTrust(match.Tool, serverName, skillName, uri, trust)
	fmt.Printf("Imported remote skill %s from %s/%s into %s\n", skillName, match.Tool, serverName, out)
	fmt.Println("Review SKILL.md and .toolkitbox-origin.json before syncing or using it.")
	return 0
}

func printRemoteSkillTrust(tool, server, skill, uri string, trust scanner.SkillTrustReport) {
	fmt.Printf("Trust review for %s from %s/%s\n", skill, tool, server)
	fmt.Printf("  sha256: %s\n", trust.Digest)
	if uri != "" {
		fmt.Printf("  origin: %s\n", uri)
	}
	fmt.Printf("  scan:   %s (%s)\n", trust.Level, trust.Summary())
	if len(trust.ToolPermissions) > 0 {
		fmt.Printf("  tools:  %s\n", strings.Join(trust.ToolPermissions, ", "))
	}
	for _, f := range trust.Findings {
		loc := ""
		if f.Line > 0 {
			loc = fmt.Sprintf(" (line %d)", f.Line)
		}
		fmt.Printf("  [%s] %s: %s%s\n", f.Severity, f.Category, f.Message, loc)
	}
}

func indexOfArg(args []string, target string) int {
	for i, a := range args {
		if a == target {
			return i
		}
	}
	return -1
}

func runCheckRemoteSkills(args []string) int {
	jsonOut, diffOut, project := false, false, false
	toolFilter := ""
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--json", "-j":
			jsonOut = true
		case "--diff":
			diffOut = true
		case "--project":
			project = true
		case "--tool":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "skills check-remote: --tool needs a value")
				return 2
			}
			i++
			toolFilter = args[i]
		case "--help", "-h":
			fmt.Fprintln(os.Stderr, "usage: toolkitbox skills check-remote [skill] [--tool <tool>] [--project] [--diff] [--json]")
			return 0
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(os.Stderr, "skills check-remote: unknown flag %s\n", a)
				return 2
			}
			pos = append(pos, a)
		}
	}
	name := ""
	if len(pos) > 0 {
		name = pos[0]
	}
	projectRoot := ""
	if project {
		projectRoot = config.FindProjectRoot("")
		if projectRoot == "" {
			fmt.Fprintln(os.Stderr, "skills check-remote: no project root detected (run inside a git repository)")
			return 2
		}
	}
	home := config.UserHome()
	res, err := scanner.CheckRemoteSkillUpdates(home, projectRoot, name, toolFilter, project)
	if err != nil {
		fmt.Fprintln(os.Stderr, "skills check-remote:", err)
		return 1
	}
	if saveErr := scanner.SaveRemoteSkillCheckResult(home, res); saveErr != nil {
		fmt.Fprintln(os.Stderr, "skills check-remote: save status:", saveErr)
	}
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(res); err != nil {
			fmt.Fprintln(os.Stderr, "skills check-remote:", err)
			return 1
		}
		return 0
	}
	if len(res.Entries) == 0 {
		fmt.Println("No imported remote skills found.")
		return 0
	}
	fmt.Printf("Remote skill check (explicit; contacted configured servers)\n")
	for _, e := range res.Entries {
		mark := "✓"
		switch e.Status {
		case "update_available", "local_modified", "origin_changed":
			mark = "!"
		case "server_missing", "fetch_error":
			mark = "x"
		}
		label := e.Skill
		if e.Server != "" {
			label += " · " + e.Server
		}
		fmt.Printf("%s %-34s %s\n", mark, label, e.Status)
		if e.Message != "" {
			fmt.Printf("    %s\n", e.Message)
		}
		if e.Trust != nil {
			fmt.Printf("    upstream scan: %s (%s)\n", e.Trust.Level, e.Trust.Summary())
		}
		if e.Diff != "" {
			if diffOut {
				fmt.Println(e.Diff)
			} else {
				fmt.Printf("    diff available; run with --diff to view, or `toolkitbox skills update-remote %s`\n", e.Skill)
			}
		}
	}
	return 0
}

func runUpdateRemoteSkill(args []string) int {
	jsonOut, dryRun, trustOK, force, project := false, false, false, false, false
	toolFilter := ""
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--json", "-j":
			jsonOut = true
		case "--dry-run":
			dryRun = true
		case "--trust":
			trustOK = true
		case "--force":
			force = true
		case "--project":
			project = true
		case "--tool":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "skills update-remote: --tool needs a value")
				return 2
			}
			i++
			toolFilter = args[i]
		case "--help", "-h":
			fmt.Fprintln(os.Stderr, "usage: toolkitbox skills update-remote <skill> [--tool <tool>] [--project] [--trust] [--force] [--dry-run] [--json]")
			return 0
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(os.Stderr, "skills update-remote: unknown flag %s\n", a)
				return 2
			}
			pos = append(pos, a)
		}
	}
	if len(pos) != 1 {
		fmt.Fprintln(os.Stderr, "usage: toolkitbox skills update-remote <skill> [--tool <tool>] [--project] [--trust] [--force] [--dry-run] [--json]")
		return 2
	}
	name := pos[0]
	projectRoot := ""
	if project {
		projectRoot = config.FindProjectRoot("")
		if projectRoot == "" {
			fmt.Fprintln(os.Stderr, "skills update-remote: no project root detected (run inside a git repository)")
			return 2
		}
	}
	home := config.UserHome()
	plan, err := scanner.PlanRemoteSkillUpdate(home, projectRoot, name, toolFilter, project)
	if err != nil {
		fmt.Fprintln(os.Stderr, "skills update-remote:", err)
		return 1
	}
	e := plan.Entry
	writeResult := func(written bool, path string) int {
		if jsonOut {
			enc := json.NewEncoder(os.Stdout)
			enc.SetEscapeHTML(false)
			enc.SetIndent("", "  ")
			_ = enc.Encode(map[string]any{
				"skill": name, "status": e.Status, "server": e.Server, "tool": e.Tool,
				"uri": e.URI, "sha256": e.RemoteDigest, "trust": e.Trust, "diff": e.Diff,
				"written": written, "path": path,
			})
			return 0
		}
		if e.Trust != nil {
			printRemoteSkillTrust(e.Tool, e.Server, name, e.URI, *e.Trust)
		}
		if e.Diff != "" {
			fmt.Print(e.Diff)
			if !strings.HasSuffix(e.Diff, "\n") {
				fmt.Println()
			}
		}
		if written {
			fmt.Printf("Updated remote skill %s from %s/%s at %s\n", name, e.Tool, e.Server, path)
			fmt.Println("A skill snapshot was recorded; undo is available in the TUI (u) or via toolkitbox restore.")
		}
		return 0
	}
	if e.Status == "server_missing" || e.Status == "fetch_error" {
		if jsonOut {
			writeResult(false, "")
			return 1
		}
		fmt.Fprintf(os.Stderr, "skills update-remote: %s (%s)\n", e.Status, e.Message)
		return 1
	}
	if e.Status == "up_to_date" {
		if jsonOut {
			return writeResult(false, e.Path)
		}
		fmt.Printf("%s is up to date with %s/%s\n", name, e.Tool, e.Server)
		return 0
	}
	if e.LocalEdited && !force && trustOK && !dryRun {
		if jsonOut {
			writeResult(false, "")
			return 1
		}
		if e.Trust != nil {
			printRemoteSkillTrust(e.Tool, e.Server, name, e.URI, *e.Trust)
		}
		if e.Diff != "" {
			fmt.Print(e.Diff)
		}
		fmt.Fprintln(os.Stderr, "Local SKILL.md was edited after import. Re-run with --force to overwrite after reviewing the diff.")
		return 1
	}
	if !trustOK {
		if jsonOut {
			writeResult(false, e.Path)
		} else if e.Trust != nil {
			printRemoteSkillTrust(e.Tool, e.Server, name, e.URI, *e.Trust)
			if e.Diff != "" {
				fmt.Print(e.Diff)
			}
			fmt.Fprintln(os.Stderr, "Nothing was written. Re-run with --trust to update this skill.")
		}
		if dryRun {
			return 0
		}
		return 1
	}
	if dryRun {
		if jsonOut {
			return writeResult(false, e.Path)
		}
		if e.Trust != nil {
			printRemoteSkillTrust(e.Tool, e.Server, name, e.URI, *e.Trust)
		}
		if e.Diff != "" {
			fmt.Print(e.Diff)
		}
		fmt.Println("Dry run: nothing was written.")
		return 0
	}
	sc := scanner.New()
	if project && projectRoot != "" {
		sc.SetProjectRoot(projectRoot)
	}
	out, err := sc.ApplyRemoteSkillUpdate(plan)
	if err != nil {
		fmt.Fprintln(os.Stderr, "skills update-remote:", err)
		return 1
	}
	if jsonOut {
		return writeResult(true, out)
	}
	return writeResult(true, out)
}
