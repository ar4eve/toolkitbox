package scanner

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ar4eve/toolkitbox/internal/config"
)

func TestProbeServerDetailedDetectsOAuthChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate",
			`Bearer resource_metadata="https://example.com/.well-known/oauth-protected-resource"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	r := ProbeServerDetailed(config.MCPServer{Name: "oauth", URL: srv.URL})

	if r.Status != "auth" {
		t.Errorf("status = %q, want auth (message: %s)", r.Status, r.Message)
	}
	if !strings.Contains(r.Message, "OAuth") {
		t.Errorf("message should explain OAuth: %q", r.Message)
	}
}

func TestProbeServerDetailedPlain401IsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	r := ProbeServerDetailed(config.MCPServer{Name: "plain", URL: srv.URL})

	if r.Status != "fail" {
		t.Errorf("status = %q, want fail", r.Status)
	}
}

func TestProbeServerDetailedUnauthorized403WithChallengeIsAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="mcp"`)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	r := ProbeServerDetailed(config.MCPServer{Name: "forbidden", URL: srv.URL})

	if r.Status != "auth" {
		t.Errorf("status = %q, want auth", r.Status)
	}
}
