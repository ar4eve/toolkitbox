package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ar4eve/toolkitbox/internal/config"
	"github.com/ar4eve/toolkitbox/internal/scanner"
)

func catalogUsage() {
	fmt.Fprintln(os.Stderr, `usage:
  toolkitbox catalog search [query] [--source all|mcp-registry|docker-mcp|github-mcp|skills.sh|links] [--limit N] [--page N] [--sort relevance|name|source] [--kind mcp|skill] [--installable] [--json] [--refresh] [--offline]
  toolkitbox catalog recent [--limit N] [--json]
  toolkitbox catalog sources [--json]`)
}

func runCatalog(args []string) int {
	if len(args) == 0 {
		catalogUsage()
		return 2
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "sources":
		return runCatalogSources(rest)
	case "search":
		return runCatalogSearch(rest)
	case "recent":
		return runCatalogRecent(rest)
	default:
		catalogUsage()
		return 2
	}
}

func runCatalogRecent(args []string) int {
	limit := 20
	jsonOut := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json" || a == "-j":
			jsonOut = true
		case a == "--limit":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "catalog recent: --limit needs a value")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 100 {
				fmt.Fprintln(os.Stderr, "catalog recent: --limit must be 1-100")
				return 2
			}
			limit = n
		case strings.HasPrefix(a, "--limit="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--limit="))
			if err != nil || n < 1 || n > 100 {
				fmt.Fprintln(os.Stderr, "catalog recent: --limit must be 1-100")
				return 2
			}
			limit = n
		case a == "--help" || a == "-h":
			catalogUsage()
			return 0
		default:
			fmt.Fprintf(os.Stderr, "catalog recent: unknown argument %s\n", a)
			return 2
		}
	}
	items := scanner.CatalogRecentSearches(config.UserHome(), limit)
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(items); err != nil {
			fmt.Fprintf(os.Stderr, "catalog recent: %v\n", err)
			return 1
		}
		return 0
	}
	if len(items) == 0 {
		fmt.Println("No recent catalog searches cached yet.")
		return 0
	}
	for _, it := range items {
		fmt.Printf("%-14s %-4d item(s)  %s  %q\n", it.Source, it.Items, it.FetchedAt.Local().Format("2006-01-02 15:04"), it.Query)
	}
	return 0
}

func runCatalogSources(args []string) int {
	jsonOut := false
	for _, a := range args {
		if a == "--json" || a == "-j" {
			jsonOut = true
			continue
		}
		fmt.Fprintf(os.Stderr, "catalog sources: unknown argument %s\n", a)
		return 2
	}
	payload := map[string]any{
		"sources":  scanner.CatalogSources(),
		"external": scanner.ExternalCatalogs(),
	}
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(payload); err != nil {
			fmt.Fprintf(os.Stderr, "catalog sources: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Println("Searchable catalog providers (searched by `toolkitbox catalog search`):")
	for _, s := range scanner.CatalogSources() {
		fmt.Printf("  %-14s %s\n", s.ID, s.Attribution)
		fmt.Printf("                 %s\n", s.Note)
		fmt.Printf("                 terms: %s\n", s.TermsURL)
	}
	fmt.Println("\nExternal directories (deep links; no automated scraping):")
	for _, s := range scanner.ExternalCatalogs() {
		fmt.Printf("  %-14s %s\n", s.ID, s.HomepageURL)
		fmt.Printf("                 %s\n", s.Note)
	}
	return 0
}

func runCatalogSearch(args []string) int {
	source := "all"
	limit := 10
	jsonOut := false
	refresh := false
	offline := false
	page := 1
	installableOnly := false
	sortMode := ""
	kind := ""
	var queryParts []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--json" || a == "-j":
			jsonOut = true
		case a == "--refresh":
			refresh = true
		case a == "--offline":
			offline = true
		case a == "--installable":
			installableOnly = true
		case a == "--sort":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "catalog search: --sort needs a value")
				return 2
			}
			i++
			sortMode = args[i]
		case strings.HasPrefix(a, "--sort="):
			sortMode = strings.TrimPrefix(a, "--sort=")
		case a == "--kind":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "catalog search: --kind needs a value")
				return 2
			}
			i++
			kind = args[i]
		case strings.HasPrefix(a, "--kind="):
			kind = strings.TrimPrefix(a, "--kind=")
		case a == "--page":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "catalog search: --page needs a value")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 100 {
				fmt.Fprintln(os.Stderr, "catalog search: --page must be 1-100")
				return 2
			}
			page = n
		case strings.HasPrefix(a, "--page="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--page="))
			if err != nil || n < 1 || n > 100 {
				fmt.Fprintln(os.Stderr, "catalog search: --page must be 1-100")
				return 2
			}
			page = n
		case a == "--source" || a == "-s":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "catalog search: --source needs a value")
				return 2
			}
			i++
			source = args[i]
		case strings.HasPrefix(a, "--source="):
			source = strings.TrimPrefix(a, "--source=")
		case a == "--limit":
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "catalog search: --limit needs a value")
				return 2
			}
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 50 {
				fmt.Fprintln(os.Stderr, "catalog search: --limit must be 1-50")
				return 2
			}
			limit = n
		case strings.HasPrefix(a, "--limit="):
			n, err := strconv.Atoi(strings.TrimPrefix(a, "--limit="))
			if err != nil || n < 1 || n > 50 {
				fmt.Fprintln(os.Stderr, "catalog search: --limit must be 1-50")
				return 2
			}
			limit = n
		case a == "--help" || a == "-h":
			catalogUsage()
			return 0
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(os.Stderr, "catalog search: unknown flag %s\n", a)
			return 2
		default:
			queryParts = append(queryParts, a)
		}
	}
	query := strings.TrimSpace(strings.Join(queryParts, " "))
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	out, err := scanner.SearchCatalogsWithOptions(ctx, config.UserHome(), query, scanner.CatalogSearchOpts{
		Source: source, Limit: limit, Force: refresh, Offline: offline,
		Sort: sortMode, Kind: kind, InstallableOnly: installableOnly, Page: page,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "catalog search: %v\n", err)
		return 2
	}
	if jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintf(os.Stderr, "catalog search: %v\n", err)
			return 1
		}
		return 0
	}
	if len(out.Sources) > 0 {
		printExternalCatalogLinks(out.Sources)
		return 0
	}
	meta := fmt.Sprintf("source: %s", source)
	if sortMode != "" {
		meta += " · sort: " + sortMode
	}
	if kind != "" {
		meta += " · kind: " + kind
	}
	if installableOnly {
		meta += " · installable only"
	}
	if page > 1 {
		meta += fmt.Sprintf(" · page %d", page)
	}
	fmt.Printf("Catalog search %q (%s)\n\n", query, meta)
	if len(out.Results) == 0 {
		fmt.Println("No sources selected.")
		return 1
	}
	anySuccess := false
	for _, res := range out.Results {
		status := ""
		if res.CacheHit {
			status = " · cached"
		}
		fmt.Printf("── %s%s\n", res.Source.Title, status)
		fmt.Printf("   %s\n", res.Source.Attribution)
		if res.Error != "" {
			fmt.Printf("   ! %s\n", res.Error)
		}
		if len(res.Items) == 0 && res.Error == "" {
			fmt.Println("   no matches")
		}
		if len(res.Items) > 0 {
			anySuccess = true
		}
		for _, it := range res.Items {
			label := it.Name
			if it.Version != "" {
				label += " " + it.Version
			}
			if it.Title != "" && !strings.EqualFold(it.Title, it.Name) {
				label += " · " + it.Title
			}
			fmt.Printf("  [%s] %s\n", it.Kind, label)
			if it.Description != "" {
				fmt.Printf("      %s\n", it.Description)
			}
			if it.Kind == "skill" {
				meta := []string{}
				if it.Repo != "" {
					meta = append(meta, it.Repo)
				}
				if it.Installs > 0 {
					meta = append(meta, fmt.Sprintf("%d installs", it.Installs))
				}
				if it.AuditStatus != "" {
					meta = append(meta, "audit: "+it.AuditStatus)
				}
				if len(meta) > 0 {
					fmt.Printf("      %s\n", strings.Join(meta, " · "))
				}
			}
			if it.InstallHint != "" {
				fmt.Printf("      install: %s\n", it.InstallHint)
			}
			if it.Kind == "mcp" && it.Source == "mcp-registry" && it.Installable {
				fmt.Printf("      add in TUI (K catalog), or: toolkitbox --registry-install %s\n", it.ID)
			}
		}
		fmt.Println()
	}
	if !anySuccess {
		return 1
	}
	return 0
}

func printExternalCatalogLinks(sources []scanner.CatalogSource) {
	fmt.Println("External directories (open in browser; toolkitbox does not scrape them):")
	for _, s := range sources {
		fmt.Printf("  %-16s %s\n", s.Title, s.HomepageURL)
		if s.Note != "" {
			fmt.Printf("                   %s\n", s.Note)
		}
	}
}
