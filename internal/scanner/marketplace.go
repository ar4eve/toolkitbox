package scanner

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// MarketplaceItem is a minimal skills.sh search result.
type MarketplaceItem struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InstallCmd  string `json:"installCmd"`
	Repo        string `json:"repo"`
	Source      string `json:"source"`
}

// SearchMarketplace queries skills.sh (fallback to empty on network error).
// It uses the public search endpoint; timeout 4s. Caller should run via tea.Cmd.
func SearchMarketplace(query string, limit int) ([]MarketplaceItem, error) {
	if limit <= 0 {
		limit = 10
	}
	if query == "" {
		query = "popular"
	}
	u := fmt.Sprintf("https://skills.sh/api/search?q=%s&limit=%d", url.QueryEscape(query), limit)
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("skills.sh %d", resp.StatusCode)
	}
	var raw struct {
		Items []MarketplaceItem `json:"items"`
		Skills []MarketplaceItem `json:"skills"`
		Results []MarketplaceItem `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	if len(raw.Items) > 0 {
		return raw.Items, nil
	}
	if len(raw.Skills) > 0 {
		return raw.Skills, nil
	}
	return raw.Results, nil
}
