package seo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// AuditComparison summarizes delta between two audit runs.
type AuditComparison struct {
	Latest   *db.SEOAuditRunRecord    `json:"latest,omitempty"`
	Previous *db.SEOAuditRunRecord    `json:"previous,omitempty"`
	Delta    map[string]int64         `json:"delta,omitempty"`
	Rules    []db.SEORuleResultRecord `json:"rules,omitempty"`
}

// Auditor evaluates stored crawl telemetry using deterministic technical SEO rules.
type Auditor struct {
	store db.Store
}

// NewAuditor constructs a deterministic technical SEO auditor.
func NewAuditor(store db.Store) *Auditor {
	return &Auditor{store: store}
}

// AuditLatestCrawl evaluates the latest completed crawl run for siteID.
func (a *Auditor) AuditLatestCrawl(ctx context.Context, siteID uint64) (db.SEOAuditRunRecord, error) {
	run, err := a.store.GetLatestCompletedCrawlRun(ctx, siteID)
	if err != nil {
		return db.SEOAuditRunRecord{}, err
	}
	return a.AuditCrawlRun(ctx, siteID, run.ID)
}

// AuditCrawlRun runs all deterministic SEO checks on crawlRunID, deduplicates findings across crawls,
// marks previously open missing findings as resolved, and persists seo_audit_runs + seo_rule_results.
func (a *Auditor) AuditCrawlRun(ctx context.Context, siteID, crawlRunID uint64) (db.SEOAuditRunRecord, error) {
	run, err := a.store.GetCrawlRun(ctx, crawlRunID)
	if err != nil {
		return db.SEOAuditRunRecord{}, err
	}
	if run.SiteID != siteID {
		return db.SEOAuditRunRecord{}, errors.New("crawl run does not belong to site")
	}

	pages, err := a.store.ListAllCrawledPagesForRun(ctx, crawlRunID)
	if err != nil {
		return db.SEOAuditRunRecord{}, err
	}
	links, err := a.store.ListCrawlLinksForRun(ctx, crawlRunID)
	if err != nil {
		return db.SEOAuditRunRecord{}, err
	}
	assets, err := a.store.ListCrawlAssetsForRun(ctx, crawlRunID)
	if err != nil {
		return db.SEOAuditRunRecord{}, err
	}
	sdItems, err := a.store.ListStructuredDataForRun(ctx, crawlRunID)
	if err != nil {
		return db.SEOAuditRunRecord{}, err
	}
	existingIssues, err := a.store.ListSEOIssuesForSite(ctx, siteID)
	if err != nil {
		return db.SEOAuditRunRecord{}, err
	}

	gscSitemaps, _ := a.store.ListGSCSitemaps(ctx, siteID)
	existingByKey := make(map[string]db.SEOFindingRecord, len(existingIssues))
	for _, iss := range existingIssues {
		existingByKey[iss.FindingKey] = iss
	}

	sdByPage := map[uint64][]db.StructuredDataRecord{}
	for _, sd := range sdItems {
		sdByPage[sd.CrawledPageID] = append(sdByPage[sd.CrawledPageID], sd)
	}
	assetsByPage := map[uint64][]db.CrawlAssetRecord{}
	for _, as := range assets {
		assetsByPage[as.CrawledPageID] = append(assetsByPage[as.CrawledPageID], as)
	}

	titleGroups := map[string][]db.CrawledPageRecord{}
	descGroups := map[string][]db.CrawledPageRecord{}
	contentGroups := map[string][]db.CrawledPageRecord{}
	for _, p := range pages {
		if p.StatusCode < 200 || p.StatusCode >= 300 || !p.IsIndexable {
			continue
		}
		if t := strings.ToLower(strings.TrimSpace(p.Title)); t != "" {
			titleGroups[t] = append(titleGroups[t], p)
		}
		if d := strings.ToLower(strings.TrimSpace(p.MetaDescription)); d != "" {
			descGroups[d] = append(descGroups[d], p)
		}
		if p.ContentHash != "" {
			contentGroups[p.ContentHash] = append(contentGroups[p.ContentHash], p)
		}
	}

	findingsByKey := map[string]db.SEOFindingInput{}
	ruleStats := map[string]*db.SEORuleResultInput{}

	addFinding := func(pageID *uint64, ruleCode, category, severity, title, affectedURL, evidence, explanation, rec string, confidence float64, kind string) {
		normAffected := strings.TrimSpace(affectedURL)
		fKey := crypto.HashTokenSHA256(fmt.Sprintf("%d|%s|%s", siteID, ruleCode, normAffected))
		if _, dup := findingsByKey[fKey]; dup {
			return
		}

		lifecycle := "new"
		if prev, ok := existingByKey[fKey]; ok {
			if prev.Status == "resolved" {
				lifecycle = "regressed"
			} else {
				lifecycle = "recurring"
			}
		}

		findingsByKey[fKey] = db.SEOFindingInput{
			CrawlRunID:      crawlRunID,
			SiteID:          siteID,
			CrawledPageID:   pageID,
			FindingKey:      fKey,
			RuleCode:        ruleCode,
			Severity:        severity,
			Category:        category,
			Title:           title,
			AffectedURL:     normAffected,
			Evidence:        evidence,
			Explanation:     explanation,
			Recommendation:  rec,
			Confidence:      confidence,
			MeasurementKind: kind,
			LifecycleState:  lifecycle,
			Status:          "open",
		}

		rs, ok := ruleStats[ruleCode]
		if !ok {
			rs = &db.SEORuleResultInput{
				RuleCode:     ruleCode,
				Category:     category,
				Severity:     severity,
				PagesChecked: uint32(len(pages)), // #nosec G115 -- len(pages) bounded
			}
			ruleStats[ruleCode] = rs
		}
		rs.AffectedCount++
		switch lifecycle {
		case "new":
			rs.NewCount++
		case "recurring":
			rs.RecurringCount++
		case "regressed":
			rs.RegressedCount++
		}
	}

	// Check sitemap errors reported by Search Console if available.
	for _, sm := range gscSitemaps {
		if sm.ErrorsCount > 0 || sm.WarningsCount > 0 {
			sev := "medium"
			if sm.ErrorsCount > 0 {
				sev = "high"
			}
			addFinding(nil, "IDX_GSC_SITEMAP_ALERT", "indexing", sev,
				"Search Console reported sitemap warnings or errors",
				sm.FeedPath,
				fmt.Sprintf("GSC reported errors=%d warnings=%d on %s", sm.ErrorsCount, sm.WarningsCount, sm.FeedPath),
				"Google Search Console detected validation or fetch problems in the submitted XML sitemap.",
				"Inspect the XML sitemap response, ensure all listed URLs return HTTP 200 without noindex directives, and resubmit.",
				1.0, "observed",
			)
		}
	}

	// Inspect run-level robots.txt telemetry recorded during crawl.
	if run.RobotsChecked && len(pages) > 0 {
		hm := parseHeaderMeta(pages[0].HeadersMetaJSON)
		if !hm.RobotsFound {
			siteBase := pages[0].URL
			if u, uErr := url.Parse(siteBase); uErr == nil {
				siteBase = u.Scheme + "://" + u.Host + "/robots.txt"
			}
			addFinding(nil, "IDX_ROBOTS_MISSING", "indexing", "low",
				"robots.txt was missing or unreachable during crawl",
				siteBase,
				fmt.Sprintf("HTTP status %d fetching robots.txt", hm.RobotsStatusCode),
				"A clear robots.txt declares crawl directives and advertises your canonical XML sitemap location.",
				"Publish a clean /robots.txt returning HTTP 200 with Sitemap: pointing to your XML sitemap.",
				0.95, "observed",
			)
		}
	}

	for _, page := range pages {
		pid := page.ID
		pagePtr := &pid
		hm := parseHeaderMeta(page.HeadersMetaJSON)

		// 1. Indexing & Crawling
		if hm.RedirectLoop {
			addFinding(pagePtr, "IDX_REDIRECT_LOOP", "indexing", "critical",
				"Redirect loop prevented page from loading",
				page.URL,
				fmt.Sprintf("Redirect chain looped after %d hops (%s)", page.RedirectHops, page.RedirectChainJSON),
				"Search engines and browsers abandon URLs caught in circular redirect loops, wasting crawl budget and breaking indexing.",
				"Fix server or Next.js rewrite/redirect rules so the URL resolves in at most one direct 301 redirect.",
				1.0, "observed",
			)
			continue
		}

		if page.StatusCode == 0 || page.StatusCode >= 400 {
			sev := "high"
			if page.StatusCode >= 500 || page.StatusCode == 0 {
				sev = "critical"
			}
			rule := "IDX_HTTP_ERROR"
			title := fmt.Sprintf("Page returned HTTP %d error", page.StatusCode)
			if page.StatusCode == 0 {
				title = "Page failed network/HTTP fetch during crawl"
			}
			addFinding(pagePtr, rule, "indexing", sev,
				title, page.URL,
				fmt.Sprintf("Requested URL %s returned status=%d (in_sitemap=%v)", page.URL, page.StatusCode, page.InSitemap),
				"Broken or server-error URLs degrade user experience and cause search engines to drop affected routes.",
				"Restore a healthy HTTP 200 route, implement a 301 redirect to a relevant destination, or remove broken URLs and sitemap entries.",
				1.0, "observed",
			)
			if page.InSitemap {
				addFinding(pagePtr, "IDX_SITEMAP_URL_ERROR", "indexing", "high",
					"URL listed in XML sitemap did not return HTTP 200",
					page.URL,
					fmt.Sprintf("Sitemap URL %s returned status %d", page.URL, page.StatusCode),
					"Sitemaps should list only canonical, indexable HTTP 200 URLs.",
					"Remove non-200 URLs from the XML sitemap and update internal links to point directly to final canonical URLs.",
					1.0, "observed",
				)
			}
			continue
		}

		if page.RedirectHops >= 2 {
			addFinding(pagePtr, "IDX_REDIRECT_CHAIN", "indexing", "medium",
				fmt.Sprintf("Redirect chain detected (%d hops)", page.RedirectHops),
				page.URL,
				fmt.Sprintf("Chain: %s -> final %s", page.RedirectChainJSON, page.FinalURL),
				"Multi-hop redirect chains slow down page delivery and dilute internal link signals.",
				"Point internal links directly to the final destination URL and collapse intermediate redirects.",
				1.0, "observed",
			)
		}

		if !page.IsIndexable && page.StatusCode >= 200 && page.StatusCode < 300 {
			sev := "medium"
			if page.InSitemap {
				sev = "high"
				addFinding(pagePtr, "IDX_SITEMAP_URL_NOINDEX", "indexing", "high",
					"Sitemap contains URL marked noindex",
					page.URL,
					fmt.Sprintf("in_sitemap=true, meta_robots=%q, x_robots_tag=%q", page.MetaRobots, hm.XRobotsTag),
					"Including noindex URLs in XML sitemaps sends conflicting indexing directives to search engines.",
					"Remove the URL from sitemap.xml if it should stay private, or remove the noindex directive if it should be indexed.",
					1.0, "observed",
				)
			} else {
				addFinding(pagePtr, "IDX_NOINDEX_PAGE", "indexing", sev,
					"Page carries noindex robots directive",
					page.URL,
					fmt.Sprintf("meta_robots=%q, x_robots_tag=%q", page.MetaRobots, hm.XRobotsTag),
					"Verify that noindex was intentionally set and not left enabled from staging on a public marketing or service page.",
					"Remove noindex if the page targets organic search traffic; otherwise keep excluded from sitemaps.",
					1.0, "observed",
				)
			}
		}

		// Canonical checks on indexable HTML pages.
		isHTML := strings.Contains(page.ContentType, "html") || page.ContentType == ""
		if page.IsIndexable && isHTML {
			if strings.TrimSpace(page.CanonicalURL) == "" {
				addFinding(pagePtr, "IDX_MISSING_CANONICAL", "indexing", "medium",
					"Indexable page is missing a canonical link tag",
					page.URL,
					"No <link rel=\"canonical\"> found in HTML head",
					"Explicit self-referencing canonicals protect against duplicate query-string or trailing-slash URL indexing.",
					"Add a self-referencing <link rel=\"canonical\"> tag matching the preferred HTTPS URL.",
					0.95, "observed",
				)
			} else {
				normFinal, _, _ := crawler.NormalizeURL(page.FinalURL, true)
				normCanon, _, errCanon := crawler.NormalizeURL(page.CanonicalURL, true)
				if errCanon == nil && normFinal != "" && normCanon != normFinal {
					addFinding(pagePtr, "IDX_CANONICAL_MISMATCH", "indexing", "medium",
						"Canonical URL differs from fetched final URL",
						page.URL,
						fmt.Sprintf("Final URL=%s, Canonical=%s", normFinal, normCanon),
						"When canonical points to another URL, search engines treat the crawled URL as non-canonical.",
						"Ensure canonical points intentionally to the authoritative URL or update internal links to target the canonical URL directly.",
						0.95, "observed",
					)
				}
			}

			if hm.HasQueryParams && (page.CanonicalURL == "" || strings.Contains(page.CanonicalURL, "?")) {
				addFinding(pagePtr, "IDX_PARAMETERIZED_DUPLICATE", "indexing", "low",
					"Parameterized URL is indexable without canonicalizing to clean route",
					page.URL,
					fmt.Sprintf("URL contains query parameters with canonical=%q", page.CanonicalURL),
					"Queryable URLs without clean canonical tags can create duplicate indexed variations.",
					"Canonicalize query variations to the clean base URL unless the parameterized route represents a distinct canonical resource.",
					0.85, "inferred",
				)
			}

			if page.InboundInternalLinks == 0 && !isRootPath(page.URL) {
				sev := "medium"
				if page.InSitemap {
					sev = "high"
				}
				addFinding(pagePtr, "IDX_ORPHAN_PAGE", "indexing", sev,
					"Crawled page has zero inbound internal links from other crawled pages",
					page.URL,
					fmt.Sprintf("inbound_internal_links=0, in_sitemap=%v, depth=%d", page.InSitemap, page.Depth),
					"Orphaned or unlinked pages are harder for search engines to discover and receive less internal PageRank.",
					"Add contextual internal links from relevant hub/service pages or navigation.",
					0.9, "observed",
				)
			}

			// 2. Metadata Checks
			titleTrim := strings.TrimSpace(page.Title)
			if titleTrim == "" {
				addFinding(pagePtr, "META_TITLE_MISSING", "metadata", "high",
					"Page is missing or has an empty <title> tag",
					page.URL,
					"Extracted title length = 0",
					"The title tag is a primary relevance and SERP display signal for search engines and users.",
					"Write a concise, unique, intent-aligned title describing the page service or topic.",
					1.0, "observed",
				)
			} else if len([]rune(titleTrim)) < 25 || len([]rune(titleTrim)) > 65 {
				addFinding(pagePtr, "META_TITLE_LENGTH", "metadata", "info",
					"Page title length falls outside typical SERP display range",
					page.URL,
					fmt.Sprintf("Diagnostic guidance: title length is %d characters (%q)", len([]rune(titleTrim)), titleTrim),
					"Title character length is diagnostic guidance rather than a strict ranking rule, though overly short or truncated titles can reduce clarity in search results.",
					"Review whether the title communicates the page value clearly within ~30–60 characters without truncation.",
					0.75, "inferred",
				)
			}

			descTrim := strings.TrimSpace(page.MetaDescription)
			if descTrim == "" {
				addFinding(pagePtr, "META_DESC_MISSING", "metadata", "medium",
					"Page is missing a meta description",
					page.URL,
					"Extracted meta description length = 0",
					"Meta descriptions help communicate page relevance and improve click-through rate in organic search results.",
					"Add a concise, accurate summary tailored to search intent (typically ~120–155 characters).",
					1.0, "observed",
				)
			} else if len([]rune(descTrim)) < 70 || len([]rune(descTrim)) > 165 {
				addFinding(pagePtr, "META_DESC_LENGTH", "metadata", "info",
					"Meta description length is outside typical snippet preview guidance",
					page.URL,
					fmt.Sprintf("Diagnostic guidance: description length is %d characters", len([]rune(descTrim))),
					"Character range is only display guidance to avoid overly sparse or truncated search snippets.",
					"Refine description phrasing so key service benefits appear clearly near the start.",
					0.7, "inferred",
				)
			}

			if !hm.HasOGTitle || !hm.HasOGDescription {
				addFinding(pagePtr, "META_SOCIAL_INCOMPLETE", "metadata", "low",
					"Incomplete OpenGraph metadata (og:title / og:description)",
					page.URL,
					fmt.Sprintf("has_og_title=%v, has_og_description=%v", hm.HasOGTitle, hm.HasOGDescription),
					"Complete OpenGraph tags ensure shared links display accurate titles and descriptions across social and partner channels.",
					"Include og:title and og:description matching page metadata.",
					0.95, "observed",
				)
			}

			// 3. Content Structure Checks
			if page.H1Count == 0 {
				addFinding(pagePtr, "CONTENT_H1_MISSING", "content", "medium",
					"Page is missing a primary H1 heading",
					page.URL,
					"h1_count=0",
					"A clear single H1 anchors topical focus for users, accessibility screen readers, and search engines.",
					"Add one descriptive H1 aligned with the primary topic of the page.",
					1.0, "observed",
				)
			} else if page.H1Count > 1 {
				addFinding(pagePtr, "CONTENT_H1_MULTIPLE", "content", "low",
					fmt.Sprintf("Multiple H1 headings found (%d)", page.H1Count),
					page.URL,
					fmt.Sprintf("h1_count=%d, first_h1=%q", page.H1Count, page.H1Text),
					"Multiple H1s can dilute heading hierarchy clarity on marketing and service pages.",
					"Keep one primary H1 and convert secondary section headers to H2/H3.",
					0.9, "observed",
				)
			}
			if hm.EmptyHeadings > 0 {
				addFinding(pagePtr, "CONTENT_HEADING_EMPTY", "content", "low",
					"Empty heading tag(s) detected in HTML",
					page.URL,
					fmt.Sprintf("empty_headings=%d", hm.EmptyHeadings),
					"Empty heading tags confuse assistive technologies and fragment semantic structure.",
					"Remove empty heading elements or replace decorative elements with styled spans/divs.",
					1.0, "observed",
				)
			}
			if len(hm.HeadingIssues) > 0 {
				addFinding(pagePtr, "CONTENT_HEADING_HIERARCHY", "content", "low",
					"Heading levels skip intermediate hierarchy steps",
					page.URL,
					strings.Join(hm.HeadingIssues, "; "),
					"Logical H1 -> H2 -> H3 progression improves accessibility and topical outline clarity.",
					"Adjust skipped heading tags so sections descend sequentially without skipping levels.",
					0.9, "observed",
				)
			}
			if page.WordCount < 150 && !isUtilityPath(page.URL) {
				addFinding(pagePtr, "CONTENT_THIN_INDICATOR", "content", "info",
					"Low extracted word count indicator (verify content completeness)",
					page.URL,
					fmt.Sprintf("Extracted visible word count = %d words (diagnostic indicator only; review intent before judging quality)", page.WordCount),
					"Word count alone does not measure page quality, but sparse copy on core service/landing pages may insufficiently answer customer questions.",
					"Review whether visitors get complete scope, process, deliverables, and FAQ clarity on this page.",
					0.65, "inferred",
				)
			}
			if page.OutboundInternalLinks < 2 {
				addFinding(pagePtr, "CONTENT_LOW_INTERNAL_LINKS", "content", "low",
					"Page contains fewer than 2 outbound internal links",
					page.URL,
					fmt.Sprintf("outbound_internal_links=%d", page.OutboundInternalLinks),
					"Contextual internal links connect related services, case details, and consultation paths.",
					"Link naturally to related service pillars or supporting technical articles.",
					0.85, "observed",
				)
			}

			// 4. Image Checks
			if page.ImagesMissingAlt > 0 {
				addFinding(pagePtr, "IMG_MISSING_ALT", "images", "medium",
					fmt.Sprintf("%d image(s) missing alt attribute", page.ImagesMissingAlt),
					page.URL,
					fmt.Sprintf("images_total=%d, images_missing_alt=%d", page.ImagesTotal, page.ImagesMissingAlt),
					"Missing alt attributes hurt accessibility and remove image search context.",
					"Add accurate, descriptive alt text describing the visual content (or alt=\"\" only for purely decorative graphics).",
					1.0, "observed",
				)
			}
			if hm.ImagesEmptyAlt > 0 && !isRootPath(page.URL) {
				addFinding(pagePtr, "IMG_EMPTY_ALT", "images", "low",
					fmt.Sprintf("%d image(s) have empty alt attributes (review decorative vs informative)", hm.ImagesEmptyAlt),
					page.URL,
					fmt.Sprintf("images_empty_alt=%d out of images_total=%d", hm.ImagesEmptyAlt, page.ImagesTotal),
					"Empty alt=\"\" is valid for decorative icons, but informational diagrams/screenshots should describe their subject.",
					"Verify empty-alt images are truly decorative; add descriptive alt text for informative visuals.",
					0.7, "inferred",
				)
			}
			if page.ImagesMissingDimensions > 0 {
				addFinding(pagePtr, "IMG_MISSING_DIMENSIONS", "images", "low",
					fmt.Sprintf("%d image(s) missing explicit width/height attributes", page.ImagesMissingDimensions),
					page.URL,
					fmt.Sprintf("images_missing_dimensions=%d out of images_total=%d", page.ImagesMissingDimensions, page.ImagesTotal),
					"Explicit image dimensions prevent Cumulative Layout Shift (CLS) while images load.",
					"Specify intrinsic width and height attributes or Next/Image aspect-ratio sizing.",
					0.95, "observed",
				)
			}
			legacyCount := 0
			largeCount := 0
			for _, as := range assetsByPage[pid] {
				if as.AssetType != "image" {
					continue
				}
				if as.ContentBytes > 200*1024 {
					largeCount++
				}
				if as.FormatHint == "png" || as.FormatHint == "jpg" || as.FormatHint == "jpeg" || as.FormatHint == "bmp" {
					legacyCount++
				}
			}
			if largeCount > 0 {
				addFinding(pagePtr, "IMG_LARGE_RESOURCE", "images", "medium",
					fmt.Sprintf("%d image asset(s) exceed 200 KB", largeCount),
					page.URL,
					fmt.Sprintf("Observed %d image assets larger than 200 KB", largeCount),
					"Large image payloads delay Largest Contentful Paint (LCP), particularly on mobile networks.",
					"Compress and resize images to rendered dimensions using WebP or AVIF.",
					0.95, "observed",
				)
			}
			if legacyCount >= 3 {
				addFinding(pagePtr, "IMG_INEFFICIENT_FORMAT", "images", "low",
					fmt.Sprintf("%d legacy raster image(s) (.jpg/.png) could use WebP/AVIF", legacyCount),
					page.URL,
					fmt.Sprintf("Detected %d PNG/JPG/BMP image references on %s", legacyCount, page.URL),
					"Modern WebP and AVIF formats typically reduce transfer size vs legacy JPEG/PNG.",
					"Serve optimized WebP/AVIF variants via Next.js Image optimization or build pipeline.",
					0.8, "inferred",
				)
			}

			// 5. Structured Data Checks
			sds := sdByPage[pid]
			if len(sds) == 0 && (isRootPath(page.URL) || strings.Contains(strings.ToLower(page.URL), "/services")) {
				addFinding(pagePtr, "SCHEMA_MISSING", "structured_data", "low",
					"No JSON-LD structured data found on key landing or service page",
					page.URL,
					"Zero <script type=\"application/ld+json\"> blocks extracted",
					"Verified Organization, Service, and BreadcrumbList JSON-LD helps search engines disambiguate business entities cleanly.",
					"Add verified JSON-LD matching real business details (Organization on home/about, Service & BreadcrumbList on service pages).",
					0.9, "observed",
				)
			}
			for _, sd := range sds {
				if !sd.IsValidJSON {
					addFinding(pagePtr, "SCHEMA_INVALID_JSON", "structured_data", "high",
						"Invalid JSON syntax in JSON-LD structured data block",
						page.URL,
						fmt.Sprintf("Validation errors: %s", sd.ValidationErrorsJSON),
						"Malformed JSON-LD prevents search engines from parsing structured business/service metadata.",
						"Fix JSON syntax errors and re-validate against Schema.org specifications.",
						1.0, "observed",
					)
				} else if sd.ValidationErrorsJSON != "" && sd.ValidationErrorsJSON != "[]" {
					addFinding(pagePtr, "SCHEMA_INVALID_STRUCTURE", "structured_data", "medium",
						fmt.Sprintf("JSON-LD (%s) missing expected basic schema fields", sd.SchemaType),
						page.URL,
						fmt.Sprintf("Schema fields check: %s", sd.ValidationErrorsJSON),
						"Basic field validation checks structural completeness without asserting Google rich-result eligibility.",
						"Populate missing required @context, @type, or core Schema.org properties using verified business facts.",
						0.9, "observed",
					)
				}
			}

			// 6. Technical Performance & Mobile Usability
			if !page.HasViewport {
				addFinding(pagePtr, "MOBILE_VIEWPORT_MISSING", "mobile", "high",
					"Missing responsive mobile <meta name=\"viewport\"> tag",
					page.URL,
					"has_viewport=false",
					"Pages without a viewport meta directive render scaled-down on mobile devices and fail mobile usability expectations.",
					"Add <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"> inside the document head.",
					1.0, "observed",
				)
			}
			if page.TTFBMS > 1800 {
				addFinding(pagePtr, "PERF_SLOW_TTFB", "performance", "high",
					fmt.Sprintf("Slow initial server response measured (%d ms TTFB)", page.TTFBMS),
					page.URL,
					fmt.Sprintf("Measured response time to first byte during crawl: %d ms (> 1800 ms)", page.TTFBMS),
					"High TTFB directly delays First Contentful Paint and Largest Contentful Paint across all client devices.",
					"Investigate upstream server caching, SSR database queries, or Nginx proxy buffering.",
					0.95, "observed",
				)
			} else if page.TTFBMS > 800 {
				addFinding(pagePtr, "PERF_SLOW_TTFB", "performance", "medium",
					fmt.Sprintf("Elevated server response time measured (%d ms TTFB)", page.TTFBMS),
					page.URL,
					fmt.Sprintf("Measured response time during crawl: %d ms (> 800 ms)", page.TTFBMS),
					"Keeping server TTFB below 800 ms creates headroom for fast Core Web Vitals.",
					"Review SSR page caching and upstream API latencies.",
					0.9, "observed",
				)
			}
			if page.ResponseBytes > 250*1024 {
				addFinding(pagePtr, "PERF_LARGE_HTML", "performance", "medium",
					fmt.Sprintf("Large HTML document payload (%d KB)", page.ResponseBytes/1024),
					page.URL,
					fmt.Sprintf("Extracted document size=%d bytes (> 256000 bytes)", page.ResponseBytes),
					"Oversized HTML documents slow network transfer, DOM parsing, and hydration.",
					"Trim inline serialized state/scripts and split heavy static sections.",
					0.95, "observed",
				)
			}
			if page.ResponseBytes > 10*1024 && hm.ContentEncoding == "" {
				addFinding(pagePtr, "PERF_MISSING_COMPRESSION", "performance", "low",
					"HTML response served without gzip/brotli Content-Encoding compression",
					page.URL,
					fmt.Sprintf("Content-Encoding header empty on %d-byte HTML response", page.ResponseBytes),
					"HTTP text compression significantly cuts HTML payload transfer time.",
					"Enable gzip/brotli compression in Nginx for HTML, CSS, JS, and JSON responses.",
					0.85, "inferred",
				)
			}
			if hm.BlockingHeadScripts > 0 || hm.BlockingStylesheets > 3 {
				addFinding(pagePtr, "PERF_RENDER_BLOCKING_HEAD", "performance", "info",
					"Potential render-blocking scripts or stylesheets detected in HTML <head>",
					page.URL,
					fmt.Sprintf("Inferred from HTML: blocking_head_scripts=%d, blocking_stylesheets=%d", hm.BlockingHeadScripts, hm.BlockingStylesheets),
					"Synchronous scripts without async/defer and multiple head stylesheets can delay First Contentful Paint.",
					"Defer non-critical scripts and verify critical CSS impact using PageSpeed Insights v5.",
					0.75, "inferred",
				)
			}
		}
	}

	// Duplicate metadata & content hash cross-page checks.
	for title, grp := range titleGroups {
		if len(grp) <= 1 {
			continue
		}
		urls := extractURLSample(grp, 4)
		for i := range grp {
			pid := grp[i].ID
			addFinding(&pid, "META_TITLE_DUPLICATE", "metadata", "medium",
				"Duplicate <title> shared across multiple indexable pages",
				grp[i].URL,
				fmt.Sprintf("Title %q duplicated across %d URLs (%s)", title, len(grp), urls),
				"Duplicate titles blur keyword differentiation between separate pages in search results.",
				"Differentiate each page's title so it reflects its unique service or intent.",
				1.0, "observed",
			)
		}
	}

	for _, grp := range descGroups {
		if len(grp) <= 1 {
			continue
		}
		urls := extractURLSample(grp, 4)
		for i := range grp {
			pid := grp[i].ID
			addFinding(&pid, "META_DESC_DUPLICATE", "metadata", "low",
				"Duplicate meta description shared across multiple pages",
				grp[i].URL,
				fmt.Sprintf("Meta description duplicated across %d URLs (%s)", len(grp), urls),
				"Unique meta descriptions help searchers distinguish between closely related pages.",
				"Write page-specific descriptions summarizing unique features on each URL.",
				1.0, "observed",
			)
		}
	}

	for hash, grp := range contentGroups {
		if len(grp) <= 1 {
			continue
		}
		urls := extractURLSample(grp, 4)
		shortHash := hash
		if len(shortHash) > 12 {
			shortHash = shortHash[:12]
		}
		for i := range grp {
			pid := grp[i].ID
			addFinding(&pid, "CONTENT_DUPLICATE_HASH", "content", "medium",
				"Multiple indexable URLs returned identical content hash",
				grp[i].URL,
				fmt.Sprintf("Content hash %s matches across %d URLs (%s)", shortHash, len(grp), urls),
				"Identical content across distinct indexable URLs risks index dilution or canonical ambiguity.",
				"Consolidate duplicate routes with 301 redirects or explicit rel=canonical to the primary URL.",
				0.95, "observed",
			)
		}
	}

	// Broken internal links detected from crawl_links.
	for _, link := range links {
		if !link.IsInternal || link.TargetStatusCode == nil {
			continue
		}
		if *link.TargetStatusCode == 0 || *link.TargetStatusCode >= 400 {
			pid := link.SourcePageID
			addFinding(&pid, "IDX_BROKEN_INTERNAL_LINK", "indexing", "high",
				fmt.Sprintf("Broken internal link pointing to HTTP %d", *link.TargetStatusCode),
				link.SourceURL+" -> "+link.TargetURL,
				fmt.Sprintf("Page %s links with anchor %q to %s which returned HTTP %d", link.SourceURL, link.AnchorText, link.TargetURL, *link.TargetStatusCode),
				"Broken internal links frustrate visitors and waste search crawler requests.",
				"Update the href target to a live canonical URL or remove the obsolete link.",
				1.0, "observed",
			)
		}
	}

	// Detect previously open findings that were NOT triggered in this complete audit -> mark resolved.
	var resolvedKeys []string
	for k, prev := range existingByKey {
		if prev.Status == "open" {
			if _, stillPresent := findingsByKey[k]; !stillPresent {
				resolvedKeys = append(resolvedKeys, k)
				rs, ok := ruleStats[prev.RuleCode]
				if !ok {
					rs = &db.SEORuleResultInput{
						RuleCode:     prev.RuleCode,
						Category:     prev.Category,
						Severity:     prev.Severity,
						PagesChecked: uint32(len(pages)), // #nosec G115 -- len(pages) bounded
					}
					ruleStats[prev.RuleCode] = rs
				}
				rs.ResolvedCount++
			}
		}
	}

	findings := make([]db.SEOFindingInput, 0, len(findingsByKey))
	for _, f := range findingsByKey {
		findings = append(findings, f)
	}
	ruleResults := make([]db.SEORuleResultInput, 0, len(ruleStats))
	for _, r := range ruleStats {
		ruleResults = append(ruleResults, *r)
	}

	score := computeHealthScore(len(pages), findings)
	summaryJSON, _ := json.Marshal(map[string]any{
		"formula": "100 - weighted normalized severity penalty (critical=18, high=9, medium=4, low=1.5, info=0) scaled by evaluated page count",
		"pages":   len(pages),
		"rules":   len(ruleResults),
	})

	return a.store.ApplySEOAuditResults(ctx, db.AuditSaveInput{
		SiteID:          siteID,
		CrawlRunID:      crawlRunID,
		HealthScore:     score,
		PagesEvaluated:  uint32(len(pages)), // #nosec G115 -- bounded
		Findings:        findings,
		ResolvedKeys:    resolvedKeys,
		RuleResults:     ruleResults,
		RuleSummaryJSON: string(summaryJSON),
	})
}

// CompareLatestAudits compares the two most recent technical SEO audit runs for siteID.
func (a *Auditor) CompareLatestAudits(ctx context.Context, siteID uint64) (AuditComparison, error) {
	runs, err := a.store.ListRecentSEOAuditRuns(ctx, siteID, 2)
	if err != nil {
		return AuditComparison{}, err
	}
	out := AuditComparison{}
	if len(runs) == 0 {
		return out, nil
	}
	latest := runs[0]
	out.Latest = &latest
	out.Rules, _ = a.store.ListSEORuleResults(ctx, latest.ID)
	if len(runs) > 1 {
		prev := runs[1]
		out.Previous = &prev
		out.Delta = map[string]int64{
			"health_score_delta":   int64(latest.HealthScore) - int64(prev.HealthScore),
			"findings_total_delta": int64(latest.FindingsTotal) - int64(prev.FindingsTotal),
			"critical_delta":       int64(latest.CriticalCount) - int64(prev.CriticalCount),
			"high_delta":           int64(latest.HighCount) - int64(prev.HighCount),
		}
	}
	return out, nil
}

type parsedHeaderMeta struct {
	XRobotsTag          string   `json:"x_robots_tag"`
	ContentEncoding     string   `json:"content_encoding"`
	HasOGTitle          bool     `json:"has_og_title"`
	HasOGDescription    bool     `json:"has_og_description"`
	EmptyHeadings       int      `json:"empty_headings"`
	HeadingIssues       []string `json:"heading_issues"`
	ImagesEmptyAlt      int      `json:"images_empty_alt"`
	BlockingHeadScripts int      `json:"blocking_head_scripts"`
	BlockingStylesheets int      `json:"blocking_stylesheets"`
	HasQueryParams      bool     `json:"has_query_params"`
	RobotsFound         bool     `json:"robots_found"`
	RobotsStatusCode    int      `json:"robots_status_code"`
	RedirectLoop        bool     `json:"redirect_loop"`
}

func parseHeaderMeta(raw string) parsedHeaderMeta {
	var hm parsedHeaderMeta
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &hm)
	}
	return hm
}

func computeHealthScore(pageCount int, findings []db.SEOFindingInput) uint16 {
	if pageCount == 0 {
		return 0
	}
	var penalty float64
	for _, f := range findings {
		switch f.Severity {
		case "critical":
			penalty += 18
		case "high":
			penalty += 9
		case "medium":
			penalty += 4
		case "low":
			penalty += 1.5
		}
	}
	denom := float64(pageCount)
	if denom < 1 {
		denom = 1
	}
	normalizedPenalty := (penalty / denom) * 2.5
	score := 100.0 - normalizedPenalty
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return uint16(score + 0.5)
}

func extractURLSample(pages []db.CrawledPageRecord, max int) string {
	n := len(pages)
	if n > max {
		n = max
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, pages[i].URL)
	}
	if len(pages) > max {
		return strings.Join(out, ", ") + fmt.Sprintf(" (+%d more)", len(pages)-max)
	}
	return strings.Join(out, ", ")
}

func isRootPath(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	return u.Path == "" || u.Path == "/"
}

func isUtilityPath(rawURL string) bool {
	low := strings.ToLower(rawURL)
	for _, s := range []string{"/contact", "/privacy", "/terms", "/login", "/legal"} {
		if strings.Contains(low, s) {
			return true
		}
	}
	return false
}
