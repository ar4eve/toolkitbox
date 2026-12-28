package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
)

// Public read-only endpoints for the additional catalog providers. They are
// variables so tests can point them at local httptest servers.
var (
	DockerAuthURL         = "https://auth.docker.io/token"
	DockerRegistryBaseURL = "https://registry-1.docker.io"
	DockerCatalogRepo     = "mcp/docker-mcp-catalog"
	DockerCatalogTag      = "latest"
	GitHubMCPBaseURL      = "https://github.com/mcp"
)

const catalogUserAgent = "toolkitbox/catalog"

type dockerCatalogFile struct {
	Title   string `json:"title"`
	Servers []struct {
		Type     string `json:"type"`
		Image    string `json:"image"`
		Endpoint string `json:"endpoint"`
		Snapshot struct {
			Server struct {
				Name        string `json:"name"`
				Title       string `json:"title"`
				Description string `json:"description"`
				Image       string `json:"image"`
				Type        string `json:"type"`
				Remote      struct {
					URL           string `json:"url"`
					TransportType string `json:"transport_type"`
				} `json:"remote"`
				Metadata struct {
					Category string   `json:"category"`
					Tags     []string `json:"tags"`
					Owner    string   `json:"owner"`
					License  string   `json:"license"`
				} `json:"metadata"`
			} `json:"server"`
		} `json:"snapshot"`
	} `json:"servers"`
}

type dockerCatalogCacheState struct {
	mu        sync.Mutex
	fetchedAt time.Time
	servers   []dockerCatalogFileServer
}

type dockerCatalogFileServer = struct {
	Type     string `json:"type"`
	Image    string `json:"image"`
	Endpoint string `json:"endpoint"`
	Snapshot struct {
		Server struct {
			Name        string `json:"name"`
			Title       string `json:"title"`
			Description string `json:"description"`
			Image       string `json:"image"`
			Type        string `json:"type"`
			Remote      struct {
				URL           string `json:"url"`
				TransportType string `json:"transport_type"`
			} `json:"remote"`
			Metadata struct {
				Category string   `json:"category"`
				Tags     []string `json:"tags"`
				Owner    string   `json:"owner"`
				License  string   `json:"license"`
			} `json:"metadata"`
		} `json:"server"`
	} `json:"snapshot"`
}

var dockerCatalogCache dockerCatalogCacheState

func resetCatalogProviderCaches() {
	dockerCatalogCache.mu.Lock()
	dockerCatalogCache.fetchedAt = time.Time{}
	dockerCatalogCache.servers = nil
	dockerCatalogCache.mu.Unlock()
}

type dockerCatalogDiskCache struct {
	FetchedAt time.Time                 `json:"fetched_at"`
	Digest    string                    `json:"digest,omitempty"`
	Servers   []dockerCatalogFileServer `json:"servers"`
}

func dockerCatalogDiskPath(home string) string {
	if strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(config.ToolkitDir(home), "catalog-docker-cache.json")
}

func loadDockerCatalogDisk(home string) (dockerCatalogDiskCache, bool) {
	var disk dockerCatalogDiskCache
	path := dockerCatalogDiskPath(home)
	if path == "" {
		return disk, false
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return disk, false
	}
	if err := json.Unmarshal(raw, &disk); err != nil || len(disk.Servers) == 0 {
		return disk, false
	}
	return disk, true
}

func saveDockerCatalogDisk(home, digest string, servers []dockerCatalogFileServer) {
	path := dockerCatalogDiskPath(home)
	if path == "" || len(servers) == 0 {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	raw, err := json.Marshal(dockerCatalogDiskCache{FetchedAt: time.Now().UTC(), Digest: digest, Servers: servers})
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func fetchDockerCatalog(ctx context.Context, home string) ([]dockerCatalogFileServer, error) {
	dockerCatalogCache.mu.Lock()
	if len(dockerCatalogCache.servers) > 0 && time.Since(dockerCatalogCache.fetchedAt) < CatalogCacheTTL {
		servers := dockerCatalogCache.servers
		dockerCatalogCache.mu.Unlock()
		return servers, nil
	}
	dockerCatalogCache.mu.Unlock()

	disk, diskOK := loadDockerCatalogDisk(home)
	if diskOK && time.Since(disk.FetchedAt) < CatalogCacheTTL {
		dockerCatalogCache.mu.Lock()
		dockerCatalogCache.servers = disk.Servers
		dockerCatalogCache.fetchedAt = disk.FetchedAt
		dockerCatalogCache.mu.Unlock()
		return disk.Servers, nil
	}
	servers, digest, err := fetchDockerCatalogNetwork(ctx)
	if err != nil {
		if diskOK && len(disk.Servers) > 0 {
			return disk.Servers, nil
		}
		return nil, err
	}
	saveDockerCatalogDisk(home, digest, servers)
	dockerCatalogCache.mu.Lock()
	dockerCatalogCache.servers = servers
	dockerCatalogCache.fetchedAt = time.Now()
	dockerCatalogCache.mu.Unlock()
	return servers, nil
}

func fetchDockerCatalogNetwork(ctx context.Context) ([]dockerCatalogFileServer, string, error) {
	client := &http.Client{}
	tokenURL := DockerAuthURL + "?service=registry.docker.io&scope=repository:" + url.PathEscape(DockerCatalogRepo) + ":pull"
	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL, nil)
	if err != nil {
		return nil, "", err
	}
	tokenReq.Header.Set("User-Agent", catalogUserAgent)
	tokenResp, err := client.Do(tokenReq)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = tokenResp.Body.Close() }()
	if tokenResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("docker auth HTTP %d", tokenResp.StatusCode)
	}
	var tokenBody struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(tokenResp.Body, 1<<20)).Decode(&tokenBody); err != nil {
		return nil, "", fmt.Errorf("decode Docker auth: %w", err)
	}
	token := tokenBody.Token
	if token == "" {
		token = tokenBody.AccessToken
	}
	if token == "" {
		return nil, "", fmt.Errorf("docker auth returned no token")
	}

	manifestURL := strings.TrimRight(DockerRegistryBaseURL, "/") + "/v2/" + DockerCatalogRepo + "/manifests/" + DockerCatalogTag
	manifestReq, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return nil, "", err
	}
	manifestReq.Header.Set("Authorization", "Bearer "+token)
	manifestReq.Header.Set("Accept", "application/vnd.docker.mcp.catalog.v1+json, application/vnd.oci.image.manifest.v1+json, application/json")
	manifestReq.Header.Set("User-Agent", catalogUserAgent)
	manifestResp, err := client.Do(manifestReq)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = manifestResp.Body.Close() }()
	if manifestResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("docker manifest HTTP %d", manifestResp.StatusCode)
	}
	var manifest struct {
		Layers []struct {
			MediaType string `json:"mediaType"`
			Digest    string `json:"digest"`
		} `json:"layers"`
	}
	if err := json.NewDecoder(io.LimitReader(manifestResp.Body, 1<<20)).Decode(&manifest); err != nil {
		return nil, "", fmt.Errorf("decode Docker manifest: %w", err)
	}
	if len(manifest.Layers) == 0 || manifest.Layers[0].Digest == "" {
		return nil, "", fmt.Errorf("docker catalog manifest has no layers")
	}
	layerDigest := manifest.Layers[0].Digest
	for _, layer := range manifest.Layers {
		if strings.Contains(layer.MediaType, "json") && layer.Digest != "" {
			layerDigest = layer.Digest
			break
		}
	}

	blobURL := strings.TrimRight(DockerRegistryBaseURL, "/") + "/v2/" + DockerCatalogRepo + "/blobs/" + layerDigest
	blobReq, err := http.NewRequestWithContext(ctx, http.MethodGet, blobURL, nil)
	if err != nil {
		return nil, "", err
	}
	blobReq.Header.Set("Authorization", "Bearer "+token)
	blobReq.Header.Set("User-Agent", catalogUserAgent)
	blobResp, err := client.Do(blobReq)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = blobResp.Body.Close() }()
	if blobResp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("docker blob HTTP %d", blobResp.StatusCode)
	}
	var cat dockerCatalogFile
	if err := json.NewDecoder(io.LimitReader(blobResp.Body, 16<<20)).Decode(&cat); err != nil {
		return nil, "", fmt.Errorf("decode Docker catalog: %w", err)
	}
	return cat.Servers, layerDigest, nil
}

type dockerCatalogProvider struct{}

func (dockerCatalogProvider) Source() CatalogSource { return builtinCatalogSources[2] }

func (dockerCatalogProvider) Search(ctx context.Context, home, query string, limit int) ([]CatalogItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	servers, err := fetchDockerCatalog(ctx, home)
	if err != nil {
		return nil, err
	}
	tokens := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	type entry struct {
		item CatalogItem
		hay  string
	}
	entries := make([]entry, 0, len(servers))
	for _, srv := range servers {
		raw := srv.Snapshot.Server
		if raw.Name == "" {
			continue
		}
		item := CatalogItem{
			Source:      "docker-mcp",
			Kind:        "mcp",
			ID:          raw.Name,
			Name:        registryServerName(raw.Name),
			Title:       raw.Title,
			Description: raw.Description,
			Author:      raw.Metadata.Owner,
		}
		remoteURL := raw.Remote.URL
		if remoteURL == "" {
			remoteURL = srv.Endpoint
		}
		if (srv.Type == "remote" || raw.Type == "remote") && remoteURL != "" {
			item.URL = remoteURL
			item.Installable = true
			item.InstallHint = remoteURL
		} else {
			image := raw.Image
			if image == "" {
				image = srv.Image
			}
			if image != "" {
				item.InstallHint = "Docker MCP image " + image + " (requires Docker MCP Toolkit)"
			} else {
				item.InstallHint = "Docker MCP Catalog entry (requires Docker MCP Toolkit)"
			}
		}
		hay := strings.ToLower(strings.Join([]string{raw.Name, raw.Title, raw.Description, raw.Image, raw.Metadata.Category, strings.Join(raw.Metadata.Tags, " ")}, " "))
		entries = append(entries, entry{item: item, hay: hay})
	}
	matches := make([]CatalogItem, 0, limit)
	for _, e := range entries {
		if !matchesAllTokens(e.hay, tokens) {
			continue
		}
		matches = append(matches, e.item)
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Title != matches[j].Title {
			return strings.ToLower(matches[i].Title) < strings.ToLower(matches[j].Title)
		}
		return matches[i].Name < matches[j].Name
	})
	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	if matches == nil {
		matches = []CatalogItem{}
	}
	return matches, nil
}

type githubCatalogResponse struct {
	Payload struct {
		MCPRegistryRoute struct {
			ServersData struct {
				Servers []struct {
					ID             string   `json:"id"`
					Name           string   `json:"name"`
					DisplayName    string   `json:"display_name"`
					Description    string   `json:"description"`
					URL            string   `json:"url"`
					FullName       string   `json:"full_name"`
					APIName        string   `json:"api_name"`
					License        string   `json:"license"`
					StargazerCount int      `json:"stargazer_count"`
					Topics         []string `json:"topics"`
					Repository     struct {
						URL string `json:"url"`
					} `json:"repository"`
				} `json:"servers"`
				Metadata struct {
					Count      int `json:"count"`
					Total      int `json:"total"`
					TotalPages int `json:"total_pages"`
				} `json:"metadata"`
			} `json:"serversData"`
		} `json:"mcpRegistryRoute"`
	} `json:"payload"`
}

type githubCatalogProvider struct{}

func (githubCatalogProvider) Source() CatalogSource { return builtinCatalogSources[3] }

func (githubCatalogProvider) Search(ctx context.Context, home, query string, limit int) ([]CatalogItem, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 10
	}
	base := strings.TrimRight(GitHubMCPBaseURL, "/")
	client := &http.Client{Timeout: 10 * time.Second}
	out := make([]CatalogItem, 0, limit)
	seen := map[string]bool{}
	totalPages := 1
	for page := 1; page <= totalPages && len(out) < limit; page++ {
		params := url.Values{}
		if q := strings.TrimSpace(query); q != "" {
			params.Set("q", q)
		}
		if page > 1 {
			params.Set("page", strconv.Itoa(page))
		}
		u := base
		if enc := params.Encode(); enc != "" {
			u += "?" + enc
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", catalogUserAgent)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		var data githubCatalogResponse
		if resp.StatusCode == http.StatusOK {
			err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&data)
		} else {
			err = fmt.Errorf("GitHub MCP Registry HTTP %d", resp.StatusCode)
		}
		_ = resp.Body.Close()
		if err != nil {
			if page == 1 {
				if strings.Contains(err.Error(), "decode GitHub MCP Registry") || strings.Contains(err.Error(), "HTTP ") {
					return nil, err
				}
				return nil, fmt.Errorf("decode GitHub MCP Registry: %w", err)
			}
			return out, nil
		}
		servers := data.Payload.MCPRegistryRoute.ServersData.Servers
		if tp := data.Payload.MCPRegistryRoute.ServersData.Metadata.TotalPages; tp > totalPages {
			totalPages = tp
		}
		if len(servers) == 0 {
			break
		}
		for _, sv := range servers {
			if len(out) >= limit {
				break
			}
			item, ok := githubServerItem(sv)
			if !ok {
				continue
			}
			key := item.Source + "\x00" + item.ID
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, item)
		}
	}
	if out == nil {
		out = []CatalogItem{}
	}
	return out, nil
}

func githubServerItem(sv struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	DisplayName    string   `json:"display_name"`
	Description    string   `json:"description"`
	URL            string   `json:"url"`
	FullName       string   `json:"full_name"`
	APIName        string   `json:"api_name"`
	License        string   `json:"license"`
	StargazerCount int      `json:"stargazer_count"`
	Topics         []string `json:"topics"`
	Repository     struct {
		URL string `json:"url"`
	} `json:"repository"`
}) (CatalogItem, bool) {
	name := sv.Name
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if name == "" {
		name = sv.APIName
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
	}
	if name == "" {
		return CatalogItem{}, false
	}
	repo := sv.Repository.URL
	if repo == "" {
		repo = sv.URL
	}
	author := ""
	if i := strings.LastIndex(sv.Name, "/"); i > 0 {
		author = sv.Name[:i]
	}
	title := sv.DisplayName
	if title == "" {
		title = sv.Name
	}
	return CatalogItem{
		Source:      "github-mcp",
		Kind:        "mcp",
		ID:          firstNonEmpty(sv.ID, sv.FullName, sv.APIName, sv.Name),
		Name:        registryServerName(name),
		Title:       title,
		Description: sv.Description,
		Author:      author,
		Repo:        repo,
		InstallHint: "Browse repo: " + firstNonEmpty(repo, "https://github.com/mcp"),
		Installable: false,
	}, true
}

func matchesAllTokens(hay string, tokens []string) bool {
	for _, tok := range tokens {
		if !strings.Contains(hay, tok) {
			return false
		}
	}
	return true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// CatalogRecentSearch is one cached catalog query for recent-search browsing.
type CatalogRecentSearch struct {
	Source    string    `json:"source"`
	Query     string    `json:"query"`
	Limit     int       `json:"limit"`
	Items     int       `json:"items"`
	FetchedAt time.Time `json:"fetched_at"`
}

// CatalogRecentSearches lists cached catalog queries newest first.
func CatalogRecentSearches(home string, limit int) []CatalogRecentSearch {
	if limit <= 0 {
		limit = 20
	}
	cache := loadCatalogCache(home)
	out := make([]CatalogRecentSearch, 0, len(cache.Entries))
	for key, entry := range cache.Entries {
		parts := strings.SplitN(key, "|", 3)
		if len(parts) != 3 {
			continue
		}
		var lim int
		_, _ = fmt.Sscanf(parts[1], "%d", &lim)
		out = append(out, CatalogRecentSearch{
			Source: parts[0], Query: parts[2], Limit: lim, Items: len(entry.Items), FetchedAt: entry.FetchedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FetchedAt.After(out[j].FetchedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// cachedItemsForSource aggregates cached entries for a source, used by offline
// browsing when there is no exact cached query.
func cachedItemsForSource(cache catalogCacheFile, source string, limit int) []CatalogItem {
	type row struct {
		at    time.Time
		items []CatalogItem
	}
	var rows []row
	for key, e := range cache.Entries {
		parts := strings.SplitN(key, "|", 3)
		if len(parts) != 3 || parts[0] != source {
			continue
		}
		rows = append(rows, row{at: e.FetchedAt, items: e.Items})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].at.After(rows[j].at) })
	var out []CatalogItem
	seen := map[string]bool{}
	for _, r := range rows {
		for _, it := range r.items {
			key := it.Source + "\x00" + it.Kind + "\x00" + it.ID
			if it.ID == "" {
				key = it.Source + "\x00" + it.Kind + "\x00" + it.Name
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, it)
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// SearchDockerCatalog searches the Docker MCP Catalog OCI artifact. Kept as a
// small helper for callers/tests that want the provider without the dispatcher.
func SearchDockerCatalog(ctx context.Context, query string, limit int) ([]CatalogItem, error) {
	return dockerCatalogProvider{}.Search(ctx, "", query, limit)
}

// DockerCatalogSummary is used by tests and doctor-like diagnostics without
// forcing a second fetch.
func DockerCatalogSummary() (servers int, fetchedAt time.Time) {
	dockerCatalogCache.mu.Lock()
	defer dockerCatalogCache.mu.Unlock()
	return len(dockerCatalogCache.servers), dockerCatalogCache.fetchedAt
}
