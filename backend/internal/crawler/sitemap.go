package crawler

import (
	"bytes"
	"context"
	"encoding/xml"
	"strings"
)

const (
	maxSitemapDepth = 2
	maxSitemapURLs  = 2500
)

type xmlSitemapIndex struct {
	Sitemaps []struct {
		Loc string `xml:"loc"`
	} `xml:"sitemap"`
}

type xmlURLSet struct {
	URLs []struct {
		Loc string `xml:"loc"`
	} `xml:"url"`
}

// DiscoverSitemapURLs safely downloads and parses XML sitemaps/sitemapindexes up to bounded limits.
func DiscoverSitemapURLs(ctx context.Context, fetcher *SafeFetcher, seedSitemaps []string, baseURL string, allowedHosts map[string]struct{}) ([]string, bool) {
	candidates := append([]string{}, seedSitemaps...)
	if len(candidates) == 0 && baseURL != "" {
		candidates = append(candidates, strings.TrimRight(baseURL, "/")+"/sitemap.xml")
	}

	seenSitemaps := map[string]struct{}{}
	seenURLs := map[string]struct{}{}
	discovered := make([]string, 0, 64)
	anyFound := false

	var walk func(smURL string, depth int)
	walk = func(smURL string, depth int) {
		if depth > maxSitemapDepth || len(discovered) >= maxSitemapURLs {
			return
		}
		if _, done := seenSitemaps[smURL]; done {
			return
		}
		seenSitemaps[smURL] = struct{}{}

		outcome, err := fetcher.Fetch(ctx, smURL, "application/xml", "text/xml", "application/rss+xml", "text/plain")
		if err != nil || outcome.StatusCode < 200 || outcome.StatusCode >= 300 || len(outcome.Body) == 0 {
			return
		}
		anyFound = true

		trimmed := bytes.TrimSpace(outcome.Body)
		var idx xmlSitemapIndex
		if xmlErr := xml.Unmarshal(trimmed, &idx); xmlErr == nil && len(idx.Sitemaps) > 0 {
			for i, child := range idx.Sitemaps {
				if i >= 15 || len(discovered) >= maxSitemapURLs {
					break
				}
				loc := strings.TrimSpace(child.Loc)
				if loc == "" {
					continue
				}
				walk(loc, depth+1)
			}
		}

		var urlset xmlURLSet
		if xmlErr := xml.Unmarshal(trimmed, &urlset); xmlErr == nil && len(urlset.URLs) > 0 {
			for _, u := range urlset.URLs {
				if len(discovered) >= maxSitemapURLs {
					break
				}
				norm, _, normErr := NormalizeURL(strings.TrimSpace(u.Loc), true)
				if normErr != nil {
					continue
				}
				host := extractLowerHost(norm)
				if _, ok := allowedHosts[host]; !ok {
					continue
				}
				if _, dup := seenURLs[norm]; dup {
					continue
				}
				seenURLs[norm] = struct{}{}
				discovered = append(discovered, norm)
			}
		}
	}

	for _, sm := range candidates {
		if len(seenSitemaps) >= 20 || len(discovered) >= maxSitemapURLs {
			break
		}
		walk(strings.TrimSpace(sm), 0)
	}
	return discovered, anyFound
}
