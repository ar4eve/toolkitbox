package scanner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// SkillsBaseURL is the skills.sh origin (override in tests).
var SkillsBaseURL = "https://skills.sh"

// MarketplaceItem is a minimal skills.sh search result.
type MarketplaceItem struct {
	ID          string `json:"id"`
	SkillID     string `json:"skillId"`
	Name        string `json:"name"`
	Description string `json:"description"`
	InstallCmd  string `json:"installCmd"`
	Repo        string `json:"repo"`
	Source      string `json:"source"`
	Installs    int    `json:"installs"`
	AuditStatus string `json:"auditStatus,omitempty"`
	Curated     bool   `json:"curated,omitempty"`
}

// UnmarshalJSON accepts both the legacy flat fields and v1 nested audit
// shapes so search results surface security status when provided.
func (it *MarketplaceItem) UnmarshalJSON(raw []byte) error {
	type alias MarketplaceItem
	var aux struct {
		alias
		Audit      json.RawMessage `json:"audit"`
		AuditState string          `json:"audit_state"`
		IsCurated  bool            `json:"isCurated"`
	}
	if err := json.Unmarshal(raw, &aux); err != nil {
		return err
	}
	*it = MarketplaceItem(aux.alias)
	if it.AuditStatus == "" {
		if aux.AuditState != "" {
			it.AuditStatus = aux.AuditState
		} else if len(aux.Audit) > 0 {
			var obj struct {
				Status  string `json:"status"`
				Verdict string `json:"verdict"`
				Passed  *bool  `json:"passed"`
			}
			if json.Unmarshal(aux.Audit, &obj) == nil {
				switch {
				case obj.Status != "":
					it.AuditStatus = obj.Status
				case obj.Verdict != "":
					it.AuditStatus = obj.Verdict
				case obj.Passed != nil && *obj.Passed:
					it.AuditStatus = "pass"
				case obj.Passed != nil:
					it.AuditStatus = "flagged"
				}
			} else {
				var s string
				if json.Unmarshal(aux.Audit, &s) == nil {
					it.AuditStatus = s
				}
			}
		}
	}
	if aux.IsCurated {
		it.Curated = true
	}
	return nil
}

// SkillAudit is the security-audit payload exposed by skills.sh v1.
type SkillAudit struct {
	Status   string   `json:"status"`
	Summary  string   `json:"summary"`
	Findings []string `json:"findings,omitempty"`
}

// SearchMarketplace queries skills.sh (fallback to empty on network error).
// The endpoint path is best-effort against the public site: callers must
// treat errors as "marketplace unavailable", never fatal. Timeout 4s.
// Caller should run via tea.Cmd.
func SearchMarketplace(query string, limit int) ([]MarketplaceItem, error) {
	if limit <= 0 {
		limit = 10
	}
	if query == "" {
		query = "popular"
	}
	// Official v1 API requires a Vercel OIDC token; when absent or rejected,
	// fall back to the public legacy endpoint so browsing still works.
	v1 := fmt.Sprintf("%s/api/v1/skills/search?q=%s&limit=%d", strings.TrimRight(SkillsBaseURL, "/"), url.QueryEscape(query), limit)
	if token := skillsAPIToken(); token != "" {
		if items, err := fetchMarketplaceWithToken(v1, token); err == nil {
			return items, nil
		}
	}
	legacy := fmt.Sprintf("%s/api/search?q=%s&limit=%d", strings.TrimRight(SkillsBaseURL, "/"), url.QueryEscape(query), limit)
	return fetchMarketplace(legacy)
}

// HasSkillsAuditToken reports whether a skills.sh API token is configured.
func HasSkillsAuditToken() bool {
	return skillsAPIToken() != ""
}

func skillsAPIToken() string {
	for _, k := range []string{"SKILLS_SH_TOKEN", "VERCEL_OIDC_TOKEN"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// FetchSkillAudit queries the skills.sh audit endpoint when a token is
// available. Errors are non-fatal for callers.
func FetchSkillAudit(source, skill string) (SkillAudit, error) {
	token := skillsAPIToken()
	if token == "" {
		return SkillAudit{}, fmt.Errorf("skills.sh audit requires SKILLS_SH_TOKEN or VERCEL_OIDC_TOKEN")
	}
	src := strings.Split(source, "/")
	for i := range src {
		src[i] = url.PathEscape(src[i])
	}
	u := fmt.Sprintf("%s/api/v1/skills/audit/%s/%s", strings.TrimRight(SkillsBaseURL, "/"), strings.Join(src, "/"), url.PathEscape(skill))
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return SkillAudit{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "toolkitbox/marketplace")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return SkillAudit{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return SkillAudit{}, fmt.Errorf("skills.sh audit %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return SkillAudit{}, err
	}
	var out SkillAudit
	if err := json.Unmarshal(raw, &out); err != nil {
		return SkillAudit{}, err
	}
	return out, nil
}

// fetchMarketplace GETs a fully-built search URL and decodes the result,
// accepting several envelope shapes plus a bare array. Split out for tests.
func fetchMarketplace(u string) ([]MarketplaceItem, error) {
	return fetchMarketplaceWithToken(u, "")
}

func fetchMarketplaceWithToken(u, token string) ([]MarketplaceItem, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "toolkitbox/marketplace")
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("marketplace unavailable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("marketplace unavailable: skills.sh %d", resp.StatusCode)
	}
	var body bytes.Buffer
	if _, err := body.ReadFrom(resp.Body); err != nil {
		return nil, err
	}
	return decodeMarketplaceBody(body.Bytes())
}

func decodeMarketplaceBody(raw []byte) ([]MarketplaceItem, error) {
	// v1 envelopes sometimes wrap the list under data.skills / data.results.
	var nested struct {
		Data struct {
			Items   []MarketplaceItem `json:"items"`
			Skills  []MarketplaceItem `json:"skills"`
			Results []MarketplaceItem `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &nested); err == nil {
		for _, list := range [][]MarketplaceItem{nested.Data.Items, nested.Data.Skills, nested.Data.Results} {
			if len(list) > 0 {
				return normalizeMarketplaceItems(list), nil
			}
		}
	}
	var env struct {
		Items   []MarketplaceItem `json:"items"`
		Skills  []MarketplaceItem `json:"skills"`
		Results []MarketplaceItem `json:"results"`
		Data    []MarketplaceItem `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err == nil {
		if len(env.Items) > 0 {
			return normalizeMarketplaceItems(env.Items), nil
		}
		if len(env.Skills) > 0 {
			return normalizeMarketplaceItems(env.Skills), nil
		}
		if len(env.Data) > 0 {
			return normalizeMarketplaceItems(env.Data), nil
		}
		if len(env.Results) > 0 {
			return normalizeMarketplaceItems(env.Results), nil
		}
	}
	// Bare-array fallback: [{"name": ...}, ...]
	var bare []MarketplaceItem
	if err := json.Unmarshal(raw, &bare); err != nil {
		return nil, fmt.Errorf("marketplace: unexpected response shape")
	}
	return normalizeMarketplaceItems(bare), nil
}

// normalizeMarketplaceItems fills derived fields from the live skills.sh
// shape ({id, source, skillId, name, installs}): the install command is
// npx skills add <source> --skill <skillId>.
func normalizeMarketplaceItems(items []MarketplaceItem) []MarketplaceItem {
	for i := range items {
		it := &items[i]
		if it.Source == "" {
			it.Source = it.Repo
		}
		if it.Repo == "" {
			it.Repo = it.Source
		}
		if it.Name == "" {
			it.Name = it.SkillID
		}
		if it.SkillID == "" && it.ID != "" {
			// id shape: owner/repo/skill
			if idx := strings.LastIndex(it.ID, "/"); idx >= 0 && idx+1 < len(it.ID) {
				it.SkillID = it.ID[idx+1:]
			}
		}
		if it.InstallCmd == "" && it.Source != "" {
			if it.SkillID != "" {
				it.InstallCmd = "npx skills add " + it.Source + " --skill " + it.SkillID
			} else {
				it.InstallCmd = "npx skills add " + it.Source
			}
		}
	}
	return items
}
