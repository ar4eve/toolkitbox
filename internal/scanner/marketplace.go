package scanner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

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
	u := fmt.Sprintf("https://skills.sh/api/search?q=%s&limit=%d", url.QueryEscape(query), limit)
	return fetchMarketplace(u)
}

// fetchMarketplace GETs a fully-built search URL and decodes the result,
// accepting several envelope shapes plus a bare array. Split out for tests.
func fetchMarketplace(u string) ([]MarketplaceItem, error) {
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
