package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// CatalogCacheTTL bounds how long search results are reused on disk. Catalog
// providers are rate-limited and ask consumers to read infrequently.
var CatalogCacheTTL = 15 * time.Minute

// CatalogSource describes a searchable provider or an external directory.
type CatalogSource struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Kind        string `json:"kind,omitempty"` // mcp | skill | directory
	Attribution string `json:"attribution,omitempty"`
	TermsURL    string `json:"terms_url,omitempty"`
	HomepageURL string `json:"homepage_url,omitempty"`
	Note        string `json:"note,omitempty"`
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// CatalogItem is a search result or external directory entry.
type CatalogItem struct {
	Source      string            `json:"source"`
	Kind        string            `json:"kind"` // mcp | skill
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Title       string            `json:"title,omitempty"`
	Description string            `json:"description,omitempty"`
	Version     string            `json:"version,omitempty"`
	Author      string            `json:"author,omitempty"`
	Repo        string            `json:"repo,omitempty"`
	SkillID     string            `json:"skill_id,omitempty"`
	Installs    int               `json:"installs,omitempty"`
	AuditStatus string            `json:"audit_status,omitempty"`
	Curated     bool              `json:"curated,omitempty"`
	URL         string            `json:"url,omitempty"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	InstallHint string            `json:"install_hint,omitempty"`
	Installable bool              `json:"installable"`
}

// MCPServer converts an MCP registry catalog item into a canonical-ready
// server definition.
func (it CatalogItem) MCPServer() config.MCPServer {
	return config.MCPServer{
		Name:    it.Name,
		Command: it.Command,
		Args:    append([]string(nil), it.Args...),
		URL:     it.URL,
		Env:     cloneStringMap(it.Env),
		Enabled: true,
	}
}

// MarketplaceItem converts a skills.sh catalog item back to the install
// picker's shape.
func (it CatalogItem) MarketplaceItem() MarketplaceItem {
	return MarketplaceItem{
		ID:          it.ID,
		SkillID:     it.SkillID,
		Name:        it.Name,
		Description: it.Description,
		InstallCmd:  it.InstallHint,
		Repo:        it.Repo,
		Source:      it.Repo,
		Installs:    it.Installs,
		AuditStatus: it.AuditStatus,
		Curated:     it.Curated,
	}
}

// CatalogProvider is one searchable catalog source.
type CatalogProvider interface {
	Source() CatalogSource
	Search(ctx context.Context, query string, limit int) ([]CatalogItem, error)
}

// CatalogResult is one source's contribution to a unified search.
type CatalogResult struct {
	Source   CatalogSource `json:"source"`
	Items    []CatalogItem `json:"items"`
	Error    string        `json:"error,omitempty"`
	CacheHit bool          `json:"cache_hit,omitempty"`
}

// CatalogSearch is the unified search response.
type CatalogSearch struct {
	Query   string          `json:"query"`
	Results []CatalogResult `json:"results"`
	Sources []CatalogSource `json:"sources,omitempty"`
}

var builtinCatalogSources = []CatalogSource{
	{
		ID:          "mcp-registry",
		Title:       "MCP Registry",
		Kind:        "mcp",
		Attribution: "Official MCP Registry (preview; metadata CC0)",
		TermsURL:    "https://modelcontextprotocol.io/registry/terms-of-service",
		HomepageURL: "https://registry.modelcontextprotocol.io/",
		Note:        "Official metadata API. Results are cached and refreshed no more than every 15 minutes.",
	},
	{
		ID:          "skills.sh",
		Title:       "skills.sh",
		Kind:        "skill",
		Attribution: "skills.sh (community audit signals, not guarantees)",
		TermsURL:    "https://skills.sh/",
		HomepageURL: "https://skills.sh/",
		Note:        "Free skill directory installed through the skills CLI. Audit details need SKILLS_SH_TOKEN or VERCEL_OIDC_TOKEN.",
	},
}

var externalCatalogLinks = []CatalogSource{
	{ID: "agensi", Title: "Agensi", Kind: "directory", HomepageURL: "https://www.agensi.io/", Note: "Paid and free skill marketplace over OAuth MCP; one active agent per account, not a local skill folder."},
	{ID: "glama", Title: "Glama", Kind: "directory", HomepageURL: "https://glama.ai/mcp/servers", Note: "Very large MCP directory; API needs a key and visible attribution, so toolkitbox does not scrape it."},
	{ID: "mcp-so", Title: "mcp.so", Kind: "directory", HomepageURL: "https://mcp.so/", Note: "Community MCP directory with setup guides; no open search API."},
	{ID: "pulsemcp", Title: "PulseMCP", Kind: "directory", HomepageURL: "https://www.pulsemcp.com/", Note: "Curated MCP directory and newsletter; partner API, automated access restricted."},
	{ID: "mcp-market", Title: "MCP Market", Kind: "directory", HomepageURL: "https://mcpmarket.com/", Note: "MCP servers and agent skills directory; browse in browser."},
	{ID: "clawhub", Title: "ClawHub", Kind: "directory", HomepageURL: "https://clawhub.ai/", Note: "OpenClaw skills registry with ClawScan signals."},
	{ID: "docker-mcp", Title: "Docker MCP Catalog", Kind: "directory", HomepageURL: "https://hub.docker.com/mcp", Note: "Signed container MCP servers; runtime requires Docker Desktop MCP Toolkit."},
	{ID: "github-mcp", Title: "GitHub MCP Registry", Kind: "directory", HomepageURL: "https://github.com/mcp", Note: "GitHub-hosted MCP server list linked to repositories."},
}

// CatalogSources lists the searchable providers in UI order.
func CatalogSources() []CatalogSource {
	return append([]CatalogSource(nil), builtinCatalogSources...)
}

// ExternalCatalogs lists directories toolkitbox links to instead of scraping.
func ExternalCatalogs() []CatalogSource {
	out := make([]CatalogSource, len(externalCatalogLinks))
	copy(out, externalCatalogLinks)
	return out
}

// BuiltinCatalogProviders returns the searchable providers.
func BuiltinCatalogProviders() []CatalogProvider {
	return []CatalogProvider{registryCatalogProvider{}, skillsCatalogProvider{}}
}

type registryCatalogProvider struct{}

func (registryCatalogProvider) Source() CatalogSource { return builtinCatalogSources[0] }

func (registryCatalogProvider) Search(ctx context.Context, query string, limit int) ([]CatalogItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	servers, err := SearchRegistry(query, limit)
	if err != nil {
		return nil, err
	}
	items := make([]CatalogItem, 0, len(servers))
	for _, rs := range servers {
		it := CatalogItem{
			Source:      "mcp-registry",
			Kind:        "mcp",
			ID:          rs.Name,
			Name:        registryServerName(rs.Name),
			Title:       rs.Title,
			Description: rs.Description,
			Version:     rs.Version,
			Author:      registryAuthor(rs.Name),
		}
		srv, convErr := RegistryToMCPServer(rs)
		if convErr != nil {
			it.InstallHint = convErr.Error()
		} else {
			it.Command = srv.Command
			it.Args = srv.Args
			it.URL = srv.URL
			it.Env = srv.Env
			it.Installable = true
			it.InstallHint = mcpHint(srv)
		}
		items = append(items, it)
	}
	return items, nil
}

func registryAuthor(full string) string {
	if i := strings.LastIndex(full, "/"); i > 0 {
		return full[:i]
	}
	return ""
}

func mcpHint(srv config.MCPServer) string {
	if srv.URL != "" {
		return srv.URL
	}
	return strings.TrimSpace(srv.Command + " " + strings.Join(srv.Args, " "))
}

type skillsCatalogProvider struct{}

func (skillsCatalogProvider) Source() CatalogSource { return builtinCatalogSources[1] }

func (skillsCatalogProvider) Search(ctx context.Context, query string, limit int) ([]CatalogItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := SearchMarketplace(query, limit)
	if err != nil {
		return nil, err
	}
	out := make([]CatalogItem, 0, len(items))
	for _, it := range items {
		id := it.ID
		if id == "" && it.Source != "" {
			id = it.Source
			if it.SkillID != "" {
				id += "/" + it.SkillID
			}
		}
		out = append(out, CatalogItem{
			Source:      "skills.sh",
			Kind:        "skill",
			ID:          id,
			Name:        it.Name,
			Description: it.Description,
			Repo:        it.Source,
			SkillID:     it.SkillID,
			Installs:    it.Installs,
			AuditStatus: it.AuditStatus,
			Curated:     it.Curated,
			InstallHint: it.InstallCmd,
			Installable: it.Source != "" && (it.SkillID != "" || it.Name != ""),
		})
	}
	return out, nil
}

type catalogCacheEntry struct {
	FetchedAt time.Time     `json:"fetched_at"`
	Items     []CatalogItem `json:"items"`
}

type catalogCacheFile struct {
	Entries map[string]catalogCacheEntry `json:"entries"`
}

func catalogCacheKey(source, query string, limit int) string {
	return fmt.Sprintf("%s|%d|%s", source, limit, strings.ToLower(strings.TrimSpace(query)))
}

func catalogCachePath(home string) string {
	return filepath.Join(config.ToolkitDir(home), "catalog-cache.json")
}

func loadCatalogCache(home string) catalogCacheFile {
	c := catalogCacheFile{Entries: map[string]catalogCacheEntry{}}
	raw, err := os.ReadFile(catalogCachePath(home))
	if err != nil {
		return c
	}
	var disk catalogCacheFile
	if json.Unmarshal(raw, &disk) == nil && disk.Entries != nil {
		c.Entries = disk.Entries
	}
	return c
}

func saveCatalogCache(home string, c catalogCacheFile) {
	now := time.Now()
	for k, e := range c.Entries {
		if now.Sub(e.FetchedAt) > 7*24*time.Hour {
			delete(c.Entries, k)
		}
	}
	if len(c.Entries) > 200 {
		type kv struct {
			k string
			t time.Time
		}
		rows := make([]kv, 0, len(c.Entries))
		for k, e := range c.Entries {
			rows = append(rows, kv{k, e.FetchedAt})
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].t.After(rows[j].t) })
		for _, r := range rows[150:] {
			delete(c.Entries, r.k)
		}
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return
	}
	dir := config.ToolkitDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	path := catalogCachePath(home)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

// SearchCatalogs queries the selected providers with a shared on-disk cache.
// Source may be "", "all", "mcp-registry", or "skills.sh". Per-source errors
// are returned in CatalogResult.Error so one failing provider never hides the
// other's results.
func SearchCatalogs(ctx context.Context, home, query, source string, limit int, force bool) (CatalogSearch, error) {
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	query = strings.TrimSpace(query)
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		source = "all"
	}
	if source == "links" || source == "external" {
		return CatalogSearch{Query: query, Sources: ExternalCatalogs()}, nil
	}
	providers := BuiltinCatalogProviders()
	var chosen []CatalogProvider
	for _, p := range providers {
		id := p.Source().ID
		if source == "all" || source == id {
			chosen = append(chosen, p)
		}
	}
	if len(chosen) == 0 {
		return CatalogSearch{}, fmt.Errorf("unknown catalog source %q (use all, mcp-registry, or skills.sh)", source)
	}
	cache := loadCatalogCache(home)
	out := CatalogSearch{Query: query, Results: make([]CatalogResult, 0, len(chosen))}
	changed := false
	for _, p := range chosen {
		src := p.Source()
		res := CatalogResult{Source: src}
		key := catalogCacheKey(src.ID, query, limit)
		if !force {
			if entry, ok := cache.Entries[key]; ok && time.Since(entry.FetchedAt) < CatalogCacheTTL {
				res.Items = append([]CatalogItem(nil), entry.Items...)
				res.CacheHit = true
				out.Results = append(out.Results, res)
				continue
			}
		}
		items, err := p.Search(ctx, query, limit)
		if err != nil {
			res.Error = err.Error()
			if e, ok := cache.Entries[key]; ok && len(e.Items) > 0 {
				res.Items = append([]CatalogItem(nil), e.Items...)
				res.CacheHit = true
				res.Error = err.Error() + " (showing cached results)"
			}
			out.Results = append(out.Results, res)
			continue
		}
		if items == nil {
			items = []CatalogItem{}
		}
		cache.Entries[key] = catalogCacheEntry{FetchedAt: time.Now(), Items: items}
		changed = true
		res.Items = append([]CatalogItem(nil), items...)
		out.Results = append(out.Results, res)
	}
	if changed {
		saveCatalogCache(home, cache)
	}
	return out, nil
}
