// Package secrets detects plaintext credentials in MCP server configuration
// values. It is deliberately conservative: references to environment
// variables are the correct pattern and must never be reported as leaks.
package secrets

import (
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

var secretKeyWords = []string{
	"TOKEN", "KEY", "SECRET", "PASSWORD", "PASSWD",
	"CREDENTIAL", "AUTHORIZATION", "COOKIE", "PRIVATE",
}

var knownPrefixes = []string{
	"sk-", "sk-proj-", "sk-ant-", "sk_live_", "sk_test_",
	"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_",
	"AKIA", "ASIA",
	"xoxb-", "xoxp-", "xoxa-", "xoxr-",
	"AIza", "ya29.", "SG.",
}

var placeholders = []string{
	"your_token_here", "your-token-here", "replace_me", "replace-me",
	"changeme", "change_me", "placeholder", "todo", "none", "null",
}

// refPattern matches environment/config references embedded in a value:
// ${VAR}, $VAR, {{ ... }}, {env:...}, {file:...}, <...>.
var refPattern = regexp.MustCompile(`\$\{[^}]*\}|\$[A-Za-z_][A-Za-z0-9_]*|\{\{[^}]*\}\}|\{(?:env|file):[^}]*\}|<[^>]*>`)

const urlMask = "REDACTED"

func containsRef(v string) bool {
	return refPattern.MatchString(v)
}

// stripReferences removes reference tokens so a value like
// "Bearer ${GITHUB_TOKEN}" is judged by its literal remainder ("Bearer").
func stripReferences(v string) string {
	out := refPattern.ReplaceAllString(v, " ")
	return strings.Join(strings.Fields(out), " ")
}

func containsKnownPrefix(v string) bool {
	for _, p := range knownPrefixes {
		if strings.Contains(v, p) {
			return true
		}
	}
	return false
}

// LooksLikeSecret reports whether key/value looks like a plaintext credential.
func LooksLikeSecret(key, value string) bool {
	v := strings.TrimSpace(value)
	if v == "" || isPlaceholder(v) {
		return false
	}
	literal := stripReferences(v)
	if literal == "" {
		return false
	}
	for _, p := range knownPrefixes {
		if strings.HasPrefix(literal, p) || strings.HasPrefix(v, p) {
			return true
		}
	}
	return keyLooksSecret(key) && len([]rune(literal)) >= 8
}

func isPlaceholder(v string) bool {
	if (strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}")) ||
		(strings.HasPrefix(v, "{{") && strings.HasSuffix(v, "}}")) ||
		// OpenCode's {file:...} and {env:...} references are the correct
		// pattern, not leaked credentials.
		(strings.HasPrefix(v, "{") && strings.HasSuffix(v, "}")) ||
		(strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) {
		return true
	}
	if strings.HasPrefix(v, "$") && !strings.ContainsAny(v, " \t") {
		return true
	}
	lower := strings.ToLower(v)
	for _, p := range placeholders {
		if lower == p {
			return true
		}
	}
	return false
}

func keyLooksSecret(key string) bool {
	upper := strings.ToUpper(key)
	for _, w := range secretKeyWords {
		if upper == w ||
			strings.HasSuffix(upper, "_"+w) || strings.HasSuffix(upper, "-"+w) ||
			strings.HasPrefix(upper, w+"_") || strings.HasPrefix(upper, w+"-") ||
			strings.Contains(upper, "_"+w+"_") {
			return true
		}
	}
	return false
}

// Mask returns a display-safe replacement that never includes the value.
func Mask(string) string {
	return "••••••••"
}

// argHit describes a secret-bearing argument. inline is true when the
// value shares the token with its flag (--api-key=secret).
type argHit struct {
	idx    int
	key    string
	inline bool
}

func scanArgs(args []string) []argHit {
	var hits []argHit
	seen := map[int]bool{}
	add := func(idx int, key string, inline bool) {
		if idx < 0 || idx >= len(args) || seen[idx] {
			return
		}
		seen[idx] = true
		hits = append(hits, argHit{idx: idx, key: key, inline: inline})
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			body := strings.TrimLeft(arg, "-")
			name, val, hasEq := strings.Cut(body, "=")
			if hasEq {
				literal := stripReferences(val)
				if literal != "" && !strings.EqualFold(literal, "true") && !strings.EqualFold(literal, "false") {
					if keyLooksSecret(name) || containsKnownPrefix(literal) {
						add(i, name, true)
					}
				}
				continue
			}
			if keyLooksSecret(name) && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				next := args[i+1]
				literal := stripReferences(next)
				if literal != "" {
					add(i+1, name, false)
				}
			}
			continue
		}
		literal := stripReferences(arg)
		if literal != "" && containsKnownPrefix(literal) {
			add(i, "args", false)
		}
	}
	return hits
}

// ScanArgs returns the argument names that carry a plaintext credential.
func ScanArgs(args []string) []string {
	var keys []string
	for _, h := range scanArgs(args) {
		keys = append(keys, h.key)
	}
	sort.Strings(keys)
	return keys
}

// SanitizeArgs returns a copy of args with detected credential values
// replaced by Mask while keeping flags readable.
func SanitizeArgs(args []string) []string {
	if len(args) == 0 {
		return args
	}
	out := append([]string(nil), args...)
	for _, h := range scanArgs(args) {
		if h.inline {
			if name, _, ok := strings.Cut(out[h.idx], "="); ok {
				out[h.idx] = name + "=" + Mask("")
			} else {
				out[h.idx] = Mask("")
			}
		} else {
			out[h.idx] = Mask("")
		}
	}
	return out
}

// ScanURL returns URL components (query keys or url.userinfo) that carry
// a plaintext credential.
func ScanURL(raw string) []string {
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	if u.User != nil {
		if pw, set := u.User.Password(); set && pw != "" && stripReferences(pw) != "" {
			seen["url.userinfo"] = true
		}
	}
	for k, vals := range u.Query() {
		for _, v := range vals {
			literal := stripReferences(v)
			if literal == "" {
				continue
			}
			if keyLooksSecret(k) || containsKnownPrefix(literal) {
				seen[k] = true
				break
			}
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// SanitizeURL returns raw with detected credential parts masked. URLs
// with no detected secret are returned unchanged (no re-encoding).
func SanitizeURL(raw string) string {
	if len(ScanURL(raw)) == 0 {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.User != nil {
		if pw, set := u.User.Password(); set && pw != "" && stripReferences(pw) != "" {
			u.User = url.UserPassword(u.User.Username(), urlMask)
		}
	}
	q := u.Query()
	changed := false
	for k, vals := range q {
		for i, v := range vals {
			if stripReferences(v) == "" {
				continue
			}
			if keyLooksSecret(k) || containsKnownPrefix(stripReferences(v)) {
				vals[i] = urlMask
				changed = true
			}
		}
		q[k] = vals
	}
	if changed {
		u.RawQuery = q.Encode()
	}
	return u.String()
}

// SanitizeSnapshot returns a copy of snap with detected credentials replaced
// by Mask in both the global MCP list and each tool's copy. Callers that need
// raw values for export must opt in explicitly.
func SanitizeSnapshot(snap scanner.Snapshot) scanner.Snapshot {
	out := snap
	out.Tools = make([]config.Tool, len(snap.Tools))
	copy(out.Tools, snap.Tools)
	for i := range out.Tools {
		out.Tools[i].MCPServers = sanitizeServers(snap.Tools[i].MCPServers)
	}
	out.MCPServers = sanitizeServers(snap.MCPServers)
	return out
}

func sanitizeServers(in []config.MCPServer) []config.MCPServer {
	out := make([]config.MCPServer, len(in))
	copy(out, in)
	for i, m := range out {
		if len(m.Env) > 0 {
			env := make(map[string]string, len(m.Env))
			for k, v := range m.Env {
				if LooksLikeSecret(k, v) {
					env[k] = Mask(v)
				} else {
					env[k] = v
				}
			}
			out[i].Env = env
		}
		if len(m.Headers) > 0 {
			headers := make(map[string]string, len(m.Headers))
			for k, v := range m.Headers {
				if LooksLikeSecret(k, v) {
					headers[k] = Mask(v)
				} else {
					headers[k] = v
				}
			}
			out[i].Headers = headers
		}
		if len(m.Args) > 0 {
			out[i].Args = SanitizeArgs(m.Args)
		}
		if m.URL != "" {
			out[i].URL = SanitizeURL(m.URL)
		}
	}
	return out
}
