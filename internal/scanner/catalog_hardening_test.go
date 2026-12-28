package scanner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDockerCatalogDiskCacheSurvivesMemoryReset(t *testing.T) {
	dockerHits, _ := setupProviderFixtures(t)
	home := t.TempDir()
	ctx := context.Background()
	if _, err := SearchCatalogsWithOptions(ctx, home, "docs", CatalogSearchOpts{Source: "docker-mcp", Limit: 5}); err != nil {
		t.Fatal(err)
	}
	hits := atomic.LoadInt64(dockerHits)
	if hits == 0 {
		t.Fatal("expected initial Docker fetch")
	}
	// Clear only the in-process cache; the disk artifact cache should serve
	// the next search without another registry round trip.
	resetCatalogProviderCaches()
	out, err := SearchCatalogsWithOptions(ctx, home, "sqlite", CatalogSearchOpts{Source: "docker-mcp", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt64(dockerHits) != hits {
		t.Fatalf("disk cache should avoid Docker fetch: hits %d -> %d", hits, atomic.LoadInt64(dockerHits))
	}
	if len(out.Results) != 1 || len(out.Results[0].Items) != 1 || out.Results[0].Items[0].Name != "sqlite" {
		t.Fatalf("disk-cached result wrong: %+v", out)
	}
	diskPath := dockerCatalogDiskPath(home)
	if fi, err := os.Stat(diskPath); err != nil || fi.Size() == 0 {
		t.Fatalf("disk cache missing: %v", err)
	}
}

func TestGitHubCatalogQueryParamAndPagination(t *testing.T) {
	page1, err := os.ReadFile(filepath.Join("testdata", "catalog", "github-page1.json"))
	if err != nil {
		t.Fatal(err)
	}
	page2, err := os.ReadFile(filepath.Join("testdata", "catalog", "github-page2.json"))
	if err != nil {
		t.Fatal(err)
	}
	var queries []string
	var pages []string
	var hits int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		queries = append(queries, r.URL.Query().Get("q"))
		pages = append(pages, r.URL.Query().Get("page"))
		if r.URL.Query().Get("page") == "2" {
			_, _ = w.Write(page2)
			return
		}
		_, _ = w.Write(page1)
	}))
	defer srv.Close()
	old := GitHubMCPBaseURL
	GitHubMCPBaseURL = srv.URL + "/mcp"
	t.Cleanup(func() { GitHubMCPBaseURL = old; resetCatalogProviderCaches() })

	home := t.TempDir()
	ctx := context.Background()
	out, err := SearchCatalogsWithOptions(ctx, home, "server", CatalogSearchOpts{Source: "github-mcp", Limit: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 1 || len(out.Results[0].Items) != 4 {
		t.Fatalf("paginated results: %+v", out.Results)
	}
	if len(queries) < 2 || queries[0] != "server" {
		t.Fatalf("GitHub query param should be q=server, got %v", queries)
	}
	if !containsString(pages, "2") {
		t.Fatalf("expected page=2 request for pagination, got pages %v (hits %d)", pages, hits)
	}
}

func TestCatalogViewFiltersSortAndPaging(t *testing.T) {
	mk := func() CatalogSearch {
		return CatalogSearch{Results: []CatalogResult{
			{Source: CatalogSource{ID: "z-source"}, Items: []CatalogItem{
				{Name: "Zeta", Kind: "mcp", Installable: true, ID: "z"},
				{Name: "Alpha", Kind: "skill", Installable: false, ID: "a"},
				{Name: "Beta", Kind: "mcp", Installable: false, ID: "b"},
			}},
			{Source: CatalogSource{ID: "a-source"}, Items: []CatalogItem{
				{Name: "Gamma", Kind: "mcp", Installable: true, ID: "g"},
			}},
		}}
	}
	out := mk()
	applyCatalogView(&out, "name", "mcp", true, 1, 1)
	if len(out.Results) != 2 {
		t.Fatalf("results = %d", len(out.Results))
	}
	if len(out.Results[0].Items) != 1 || out.Results[0].Items[0].Name != "Zeta" {
		t.Fatalf("filtered mcp+installable items wrong: %+v", out.Results[0].Items)
	}
	if len(out.Results[1].Items) != 1 || out.Results[1].Items[0].Name != "Gamma" {
		t.Fatalf("filtered second source wrong: %+v", out.Results[1].Items)
	}
	out2 := mk()
	applyCatalogView(&out2, "source", "", false, 2, 1)
	if out2.Results[0].Source.ID != "a-source" || out2.Results[1].Source.ID != "z-source" {
		t.Fatalf("source sort wrong: %+v", out2.Results)
	}
	if len(out2.Results[1].Items) != 2 || out2.Results[1].Items[0].Name != "Alpha" {
		t.Fatalf("name sort/paging wrong: %+v", out2.Results[1].Items)
	}
	if _, err := SearchCatalogsWithOptions(context.Background(), t.TempDir(), "x", CatalogSearchOpts{Source: "mcp-registry", Sort: "bogus"}); err == nil || !strings.Contains(err.Error(), "unknown catalog sort") {
		t.Fatalf("expected sort validation error, got %v", err)
	}
	if raw, err := json.Marshal(CatalogSearch{Query: "x", Page: 2, Sort: "name", Kind: "mcp"}); err != nil || !strings.Contains(string(raw), `"page":2`) {
		t.Fatalf("CatalogSearch JSON controls missing: %s %v", raw, err)
	}
}

func containsString(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
