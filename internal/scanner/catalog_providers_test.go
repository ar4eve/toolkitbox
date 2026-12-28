package scanner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func setupProviderFixtures(t *testing.T) (*int64, *int64) {
	t.Helper()
	var dockerHits, githubHits int64
	dockerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&dockerHits, 1)
		switch {
		case r.URL.Path == "/token":
			_, _ = w.Write([]byte(`{"token":"tok"}`))
		case strings.Contains(r.URL.Path, "/manifests/"):
			_, _ = w.Write([]byte(`{"layers":[{"mediaType":"application/json","digest":"sha256:layer"}]}`))
		case strings.Contains(r.URL.Path, "/blobs/"):
			_, _ = w.Write([]byte(`{"title":"Docker Test","servers":[
			 {"type":"remote","endpoint":"https://docs.example.test/mcp","snapshot":{"server":{"name":"docs","title":"Docs Search","description":"Search docs remotely","type":"remote","remote":{"url":"https://docs.example.test/mcp","transport_type":"streamable-http"},"metadata":{"category":"docs","tags":["documentation"],"owner":"docker"}}}},
			 {"type":"image","image":"mcp/sqlite@sha256:deadbeef","snapshot":{"server":{"name":"sqlite","title":"SQLite","description":"Local database server","type":"server","image":"mcp/sqlite@sha256:deadbeef","metadata":{"category":"database","tags":["sql"],"owner":"docker"}}}}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(dockerSrv.Close)
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&githubHits, 1)
		_, _ = w.Write([]byte(`{"payload":{"mcpRegistryRoute":{"serversData":{"servers":[
		  {"id":"io.github.acme/context","name":"acme/context","display_name":"Context Server","description":"Context for docs","url":"https://github.com/acme/context","full_name":"io.github.acme/context","api_name":"io.github.acme/context","topics":["mcp","documentation"]}
		]}}}}`))
	}))
	t.Cleanup(ghSrv.Close)
	oldAuth, oldReg, oldGH := DockerAuthURL, DockerRegistryBaseURL, GitHubMCPBaseURL
	DockerAuthURL, DockerRegistryBaseURL, GitHubMCPBaseURL = dockerSrv.URL+"/token", dockerSrv.URL, ghSrv.URL+"/mcp"
	resetCatalogProviderCaches()
	t.Cleanup(func() {
		DockerAuthURL, DockerRegistryBaseURL, GitHubMCPBaseURL = oldAuth, oldReg, oldGH
		resetCatalogProviderCaches()
	})
	return &dockerHits, &githubHits
}

func TestDockerAndGitHubCatalogProviders(t *testing.T) {
	dockerHits, _ := setupProviderFixtures(t)
	home := t.TempDir()
	ctx := context.Background()
	out, err := SearchCatalogsWithOptions(ctx, home, "docs", CatalogSearchOpts{Source: "docker-mcp", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 1 || len(out.Results[0].Items) != 1 {
		t.Fatalf("docker results: %+v", out.Results)
	}
	it := out.Results[0].Items[0]
	if it.Source != "docker-mcp" || !it.Installable || it.URL != "https://docs.example.test/mcp" {
		t.Fatalf("remote docker item wrong: %+v", it)
	}
	// Second query uses the in-process Docker catalog cache, not re-downloading.
	hitsBefore := atomic.LoadInt64(dockerHits)
	out2, err := SearchCatalogsWithOptions(ctx, home, "sqlite", CatalogSearchOpts{Source: "docker-mcp", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt64(dockerHits) != hitsBefore {
		t.Fatalf("Docker catalog should be cached in-process: hits %d -> %d", hitsBefore, atomic.LoadInt64(dockerHits))
	}
	if len(out2.Results[0].Items) != 1 || out2.Results[0].Items[0].Installable || !strings.Contains(out2.Results[0].Items[0].InstallHint, "Docker MCP Toolkit") {
		t.Fatalf("local docker item should be search-only: %+v", out2.Results[0].Items)
	}

	gh, err := SearchCatalogsWithOptions(ctx, home, "context", CatalogSearchOpts{Source: "github-mcp", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(gh.Results[0].Items) != 1 {
		t.Fatalf("github results: %+v", gh.Results)
	}
	ghi := gh.Results[0].Items[0]
	if ghi.Source != "github-mcp" || ghi.Name != "context" || ghi.Repo == "" || ghi.Installable {
		t.Fatalf("github item wrong: %+v", ghi)
	}

	recent := CatalogRecentSearches(home, 10)
	if len(recent) < 3 {
		t.Fatalf("recent searches = %+v", recent)
	}
	foundDocs := false
	for _, r := range recent {
		if r.Source == "docker-mcp" && r.Query == "docs" && r.Items == 1 {
			foundDocs = true
		}
	}
	if !foundDocs {
		t.Fatalf("recent searches missing docker query: %+v", recent)
	}

	// Offline empty query browses cached items without any provider call.
	beforeDocker := atomic.LoadInt64(dockerHits)
	offline, err := SearchCatalogsWithOptions(ctx, home, "", CatalogSearchOpts{Source: "docker-mcp", Limit: 5, Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt64(dockerHits) != beforeDocker {
		t.Fatal("offline browse must not call Docker")
	}
	if len(offline.Results[0].Items) != 2 || !offline.Results[0].CacheHit || !strings.Contains(offline.Results[0].Error, "recent searches") {
		t.Fatalf("offline browse result: %+v", offline.Results[0])
	}
}
