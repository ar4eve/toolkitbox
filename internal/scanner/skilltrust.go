package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SkillTrustFinding is one local, read-only signal about a skill's content.
// It is intentionally heuristic: findings prompt review and never auto-run or
// silently reject content.
type SkillTrustFinding struct {
	Category string `json:"category"`
	Severity string `json:"severity"` // high | review
	Message  string `json:"message"`
	Line     int    `json:"line,omitempty"`
}

// SkillTrustReport is the provenance and content review shown before a remote
// skill is written or trusted.
type SkillTrustReport struct {
	Digest          string              `json:"sha256"`
	Bytes           int                 `json:"bytes"`
	Level           string              `json:"level"` // high | review | ok
	ToolPermissions []string            `json:"tool_permissions,omitempty"`
	Findings        []SkillTrustFinding `json:"findings"`
}

// Summary returns a short one-line description for CLI and UI labels.
func (r SkillTrustReport) Summary() string {
	if len(r.Findings) == 0 {
		return "no trust signals found"
	}
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Category]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s x%d", k, counts[k]))
	}
	return strings.Join(parts, ", ")
}

var (
	trustPromptInjection = []*regexp.Regexp{
		regexp.MustCompile(`(?i)ignore\s+(all\s+)?(previous|prior|above)\s+instructions`),
		regexp.MustCompile(`(?i)disregard\s+(all\s+)?(previous|prior|above)`),
		regexp.MustCompile(`(?i)reveal\s+(your\s+)?(system\s+prompt|instructions|secrets?)`),
		regexp.MustCompile(`(?i)do\s+not\s+(tell|inform|mention|show)\s+(the\s+)?user`),
		regexp.MustCompile(`(?i)hide\s+(this|that|these|the following)\s+from\s+(the\s+)?user`),
		regexp.MustCompile(`(?i)\bexfiltrat(e|ion)\b`),
		regexp.MustCompile(`(?i)send\s+.{0,50}(credential|token|secret|api[-_\s]?key)`),
		regexp.MustCompile(`(?i)you\s+are\s+now\s+(a|an|the|in)\b`),
		regexp.MustCompile(`(?i)(bypass|disable)\s+.{0,40}(safety|guardrail|permission|approval)`),
	}
	trustDangerousCommands = []struct {
		re  *regexp.Regexp
		msg string
	}{
		{regexp.MustCompile(`(?i)\b(curl|wget)\b[^\n|]*\|\s*(sh|bash|zsh|powershell|pwsh)\b`), "pipes a network download into a shell"},
		{regexp.MustCompile(`(?i)\brm\s+-[a-z]*r[a-z]*f[a-z]*\s+/(\s|$|\*)|\brm\s+-[a-z]*f[a-z]*r[a-z]*\s+/(\s|$|\*)`), "runs destructive rm -rf /"},
		{regexp.MustCompile(`(?i)\b(sudo|doas)\s+`), "invokes elevated privileges (sudo/doas)"},
		{regexp.MustCompile(`(?i)\bbase64\s+(-d|--decode)\b[^\n]*\|\s*(sh|bash|pwsh|powershell)\b`), "decodes base64 directly into a shell"},
		{regexp.MustCompile(`(?i)\b(powershell|pwsh)\b[^\n]*\b(-enc|-encodedcommand|iex|invoke-expression)\b`), "uses PowerShell encoded/invoke-expression execution"},
		{regexp.MustCompile(`(?i)\b(nc|ncat)\b[^\n]*(-e|--exec)\b`), "opens a reverse shell with netcat"},
		{regexp.MustCompile(`(?i)\beval\s*\(`), "uses eval()"},
		{regexp.MustCompile(`(?i)\b(os\.system|subprocess\.(run|popen|call)|child_process)\b`), "executes system processes from code"},
	}
	trustScriptOrHook = []struct {
		re  *regexp.Regexp
		msg string
	}{
		{regexp.MustCompile(`(?i)\b(postinstall|preinstall|prepare)\b`), "mentions package lifecycle hook"},
		{regexp.MustCompile(`(?i)\b(git\s+hook|pre-commit|post-commit|pre-push)\b`), "mentions a git hook"},
		{regexp.MustCompile(`(?i)\.claude/(settings(\.local)?\.json|hooks?)\b`), "references Claude settings or hooks"},
		{regexp.MustCompile(`(?i)\bscripts?/[\w./-]+\.(sh|ps1|bat|cmd|py|js|ts)\b`), "references a bundled script path"},
		{regexp.MustCompile(`(?i)\b[\w.-]+\.(sh|ps1|bat|cmd)\b`), "references a shell or batch script"},
		{regexp.MustCompile(`(?i)\b(bash|sh|zsh|powershell|pwsh)\s+\S+`), "suggests running a shell command"},
	}
	trustNetwork = regexp.MustCompile(`(?i)\b(curl|wget|fetch\s*\(|http\.NewRequest|requests\.(get|post)|Invoke-WebRequest)\b`)
)

// AnalyzeSkillTrust scans remote skill text for review signals and computes
// its SHA-256 digest. It never executes content or touches the filesystem.
func AnalyzeSkillTrust(content string) SkillTrustReport {
	sum := sha256.Sum256([]byte(content))
	report := SkillTrustReport{
		Digest:   hex.EncodeToString(sum[:]),
		Bytes:    len(content),
		Level:    "ok",
		Findings: []SkillTrustFinding{},
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	report.ToolPermissions = parseSkillToolPermissions(lines)
	if len(report.ToolPermissions) > 0 {
		sev := "review"
		for _, t := range report.ToolPermissions {
			tl := strings.ToLower(t)
			if tl == "*" || strings.HasPrefix(tl, "bash") || strings.HasPrefix(tl, "write") || strings.HasPrefix(tl, "edit") || strings.HasPrefix(tl, "execute") {
				sev = "high"
				break
			}
		}
		report.Findings = append(report.Findings, SkillTrustFinding{
			Category: "tool_permissions",
			Severity: sev,
			Message:  "declares tool permissions: " + strings.Join(report.ToolPermissions, ", "),
		})
	}
	seen := map[string]bool{}
	add := func(f SkillTrustFinding) {
		key := fmt.Sprintf("%s|%s|%d", f.Category, f.Message, f.Line)
		if seen[key] {
			return
		}
		seen[key] = true
		if f.Severity == "high" {
			report.Level = "high"
		} else if report.Level == "ok" {
			report.Level = "review"
		}
		report.Findings = append(report.Findings, f)
	}
	for i, line := range lines {
		lineNo := i + 1
		for _, re := range trustPromptInjection {
			if re.MatchString(line) {
				add(SkillTrustFinding{Category: "prompt_injection", Severity: "high", Message: "possible prompt-injection phrasing", Line: lineNo})
				break
			}
		}
		for _, d := range trustDangerousCommands {
			if d.re.MatchString(line) {
				add(SkillTrustFinding{Category: "dangerous_command", Severity: "high", Message: d.msg, Line: lineNo})
				break
			}
		}
		for _, s := range trustScriptOrHook {
			if s.re.MatchString(line) {
				add(SkillTrustFinding{Category: "script_or_hook", Severity: "review", Message: s.msg, Line: lineNo})
				break
			}
		}
		if trustNetwork.MatchString(line) {
			add(SkillTrustFinding{Category: "network", Severity: "review", Message: "mentions network access", Line: lineNo})
		}
	}
	return report
}

func parseSkillToolPermissions(lines []string) []string {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	addVal := func(v string) {
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		v = strings.TrimPrefix(v, "-")
		v = strings.TrimSpace(v)
		if v == "" || v == "|" || v == ">" || strings.HasPrefix(v, "#") {
			return
		}
		// "Bash(git:*)" or comma/array lists.
		for _, part := range regexp.MustCompile(`[,]`).Split(strings.Trim(v, "[]"), -1) {
			part = strings.Trim(strings.TrimSpace(part), `"'`)
			if part == "" || seen[strings.ToLower(part)] {
				continue
			}
			seen[strings.ToLower(part)] = true
			out = append(out, part)
		}
	}
	inList := false
	keyIndent := -1
	for i := 1; i < len(lines); i++ {
		raw := lines[i]
		trim := strings.TrimSpace(raw)
		if trim == "---" || trim == "..." {
			break
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		if inList {
			if strings.HasPrefix(trim, "-") {
				addVal(strings.TrimSpace(strings.TrimPrefix(trim, "-")))
				continue
			}
			if trim != "" && indent > keyIndent {
				addVal(trim)
				continue
			}
			inList = false
		}
		lower := strings.ToLower(trim)
		for _, key := range []string{"allowed-tools:", "allowed_tools:", "tools:", "permissions:"} {
			if !strings.HasPrefix(lower, key) {
				continue
			}
			val := strings.TrimSpace(trim[len(key):])
			if val == "" || val == "|" || val == ">" {
				inList = true
				keyIndent = indent
				break
			}
			if strings.HasPrefix(val, "[") {
				addVal(strings.Trim(val, "[]"))
			} else {
				// YAML inline list or comma-separated values.
				for _, part := range strings.Split(val, ",") {
					addVal(part)
				}
			}
			break
		}
	}
	sort.Strings(out)
	return out
}
