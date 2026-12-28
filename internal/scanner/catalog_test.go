package scanner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSearchCatalogsUnifiedAndCached(t *testing.T) {
	t.Setenv("SKILLS_SH_TOKEN", "")
	t.Setenv("VERCEL_OIDC_TOKEN", "")
	var registryHits, skillsHits int64
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&registryHits, 1)
		_, _ = w.Write([]byte(`{"servers":[
	  {"server":{"name":"io.test/demo","title":"Demo MCP","description":"test server","version":"1.2.3","packages":[{"registryType":"npm","identifier":"@test/demo","version":"1.2.3"}]}}
	]}`))
	}))
	defer reg.Close()
	sk := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&skillsHits, 1)
		_, _ = w.Write([]byte(`{"items":[{"id":"owner/repo/demo-skill","name":"Demo Skill","description":"test skill","source":"owner/repo","skillId":"demo-skill","installs":42}]}`))
	}))
	defer sk.Close()
	var dockerHits, githubHits int64
	dockerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&dockerHits, 1)
		switch {
		case r.URL.Path == "/token":
			_, _ = w.Write([]byte(`{"token":"t"}`))
		case strings.Contains(r.URL.Path, "/manifests/"):
			_, _ = w.Write([]byte(`{"layers":[{"mediaType":"application/json","digest":"sha256:abc"}]}`))
		case strings.Contains(r.URL.Path, "/blobs/"):
			_, _ = w.Write([]byte(`{"title":"Docker","servers":[
			  {"type":"remote","endpoint":"https://demo.example/mcp","snapshot":{"server":{"name":"demo","title":"Demo Docker","description":"docker demo","type":"remote","remote":{"url":"https://demo.example/mcp","transport_type":"streamable-http"},"metadata":{"category":"test","tags":["demo"]}}}}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer dockerSrv.Close()
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&githubHits, 1)
		_, _ = w.Write([]byte(`{"payload":{"mcpRegistryRoute":{"serversData":{"servers":[
		  {"id":"io.github.test/demo","name":"test/demo","display_name":"Demo GitHub","description":"github demo","url":"https://github.com/test/demo","full_name":"io.github.test/demo","api_name":"io.github.test/demo"}
		]}}}}`))
	}))
	defer ghSrv.Close()
	oldReg, oldSk := RegistryBaseURL, SkillsBaseURL
	oldDockerAuth, oldDockerReg, oldGH := DockerAuthURL, DockerRegistryBaseURL, GitHubMCPBaseURL
	RegistryBaseURL, SkillsBaseURL = reg.URL, sk.URL
	DockerAuthURL, DockerRegistryBaseURL, GitHubMCPBaseURL = dockerSrv.URL+"/token", dockerSrv.URL, ghSrv.URL+"/mcp"
	resetCatalogProviderCaches()
	t.Cleanup(func() {
		RegistryBaseURL, SkillsBaseURL = oldReg, oldSk
		DockerAuthURL, DockerRegistryBaseURL, GitHubMCPBaseURL = oldDockerAuth, oldDockerReg, oldGH
		resetCatalogProviderCaches()
	})

	home := t.TempDir()
	out, err := SearchCatalogs(context.Background(), home, "demo", "all", 5, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 4 {
		t.Fatalf("results = %d, want 4", len(out.Results))
	}
	mcp := out.Results[0]
	if len(mcp.Items) != 1 || mcp.Items[0].Kind != "mcp" || !mcp.Items[0].Installable {
		t.Fatalf("unexpected mcp result: %+v", mcp)
	}
	if mcp.Items[0].Name != "demo" || mcp.Items[0].Version != "1.2.3" || mcp.Items[0].InstallHint == "" {
		t.Fatalf("mcp item conversion incomplete: %+v", mcp.Items[0])
	}
	skill := out.Results[1]
	if len(skill.Items) != 1 || skill.Items[0].Kind != "skill" || skill.Items[0].SkillID != "demo-skill" || skill.Items[0].Repo != "owner/repo" {
		t.Fatalf("unexpected skill result: %+v", skill)
	}
	if mi := skill.Items[0].MarketplaceItem(); mi.Source != "owner/repo" || mi.SkillID != "demo-skill" || mi.Name != "Demo Skill" {
		t.Fatalf("marketplace conversion wrong: %+v", mi)
	}
	for _, res := range out.Results {
		if res.CacheHit {
			t.Fatalf("first search should not be a cache hit: %s", res.Source.ID)
		}
		if res.Error != "" {
			t.Fatalf("source %s error: %s", res.Source.ID, res.Error)
		}
	}
	if len(out.Results[2].Items) != 1 || !out.Results[2].Items[0].Installable || out.Results[2].Items[0].URL != "https://demo.example/mcp" {
		t.Fatalf("docker result wrong: %+v", out.Results[2])
	}
	if len(out.Results[3].Items) != 1 || out.Results[3].Items[0].Source != "github-mcp" || out.Results[3].Items[0].Repo == "" {
		t.Fatalf("github result wrong: %+v", out.Results[3])
	}

	// Second search uses the TTL cache and must not hit either provider.
	out2, err := SearchCatalogs(context.Background(), home, " Demo ", "", 5, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range out2.Results {
		if !r.CacheHit {
			t.Errorf("source %s should have been served from cache", r.Source.ID)
		}
	}
	if registryHits != 1 || skillsHits != 1 || githubHits != 1 || dockerHits == 0 {
		t.Fatalf("network hits = registry %d skills %d github %d docker %d", registryHits, skillsHits, githubHits, dockerHits)
	}

	// Force bypasses the cache.
	if _, err := SearchCatalogs(context.Background(), home, "demo", "mcp-registry", 5, true); err != nil {
		t.Fatal(err)
	}
	if registryHits != 2 {
		t.Fatalf("force refresh hits = %d, want 2", registryHits)
	}

	// Provider error falls back to cached items with a note once the TTL expires.
	oldTTL := CatalogCacheTTL
	CatalogCacheTTL = 0
	t.Cleanup(func() { CatalogCacheTTL = oldTTL })
	reg.Close()
	out3, err := SearchCatalogs(context.Background(), home, "demo", "mcp-registry", 5, false)
	if err != nil {
		t.Fatal(err)
	}
	if out3.Results[0].Error == "" || len(out3.Results[0].Items) != 1 || !out3.Results[0].CacheHit {
		t.Fatalf("expected cached fallback on provider error: %+v", out3.Results[0])
	}

	if _, err := SearchCatalogs(context.Background(), home, "demo", "nope", 5, false); err == nil {
		t.Fatal("unknown source should fail")
	}
	links, err := SearchCatalogs(context.Background(), home, "", "links", 5, false)
	if err != nil || len(links.Sources) == 0 {
		t.Fatalf("links source should return external directories: %+v %v", links, err)
	}
	foundAgensi := false
	for _, s := range links.Sources {
		if s.ID == "agensi" && s.HomepageURL == "https://www.agensi.io/" {
			foundAgensi = true
		}
	}
	if !foundAgensi {
		t.Fatal("external directories missing Agensi link")
	}
}

func TestSearchCatalogsOfflineUsesCacheOnly(t *testing.T) {
	t.Setenv("SKILLS_SH_TOKEN", "")
	t.Setenv("VERCEL_OIDC_TOKEN", "")
	var hits int64
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&hits, 1)
		_, _ = w.Write([]byte(`{"servers":[{"server":{"name":"io.test/offline","version":"1.0.0","packages":[{"registryType":"npm","identifier":"@test/offline","version":"1.0.0"}]}}]}`))
	}))
	defer reg.Close()
	old := RegistryBaseURL
	RegistryBaseURL = reg.URL
	t.Cleanup(func() { RegistryBaseURL = old })
	home := t.TempDir()
	if _, err := SearchCatalogs(context.Background(), home, "offline", "mcp-registry", 5, false); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("seed hits = %d, want 1", hits)
	}
	out, err := SearchCatalogsWithOptions(context.Background(), home, "offline", CatalogSearchOpts{Source: "mcp-registry", Limit: 5, Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	if hits != 1 || !out.Results[0].CacheHit || len(out.Results[0].Items) != 1 {
		t.Fatalf("offline should read cache without network: hits=%d res=%+v", hits, out.Results[0])
	}
	missing, err := SearchCatalogsWithOptions(context.Background(), home, "never-cached", CatalogSearchOpts{Source: "mcp-registry", Limit: 5, Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	if missing.Results[0].Error == "" || len(missing.Results[0].Items) != 0 {
		t.Fatalf("offline cache miss should report an error: %+v", missing.Results[0])
	}
}
