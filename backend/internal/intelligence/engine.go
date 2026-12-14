package intelligence

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// RefreshSummary reports unified opportunities generated without AI dependencies.
type RefreshSummary struct {
	SiteID             uint64 `json:"site_id"`
	OpportunitiesSaved int    `json:"opportunities_saved"`
	TechnicalInputs    int    `json:"technical_inputs"`
	KeywordInputs      int    `json:"keyword_inputs"`
	PageSpeedInputs    int    `json:"pagespeed_inputs"`
	CompetitorGapInput int    `json:"competitor_gap_inputs"`
}

// DiscoveryResult summarizes autonomous competitor discovery and gap creation.
type DiscoveryResult struct {
	SiteID              uint64   `json:"site_id"`
	CompetitorsAnalyzed int      `json:"competitors_analyzed"`
	DiscoveredDomains   []string `json:"discovered_domains"`
	SkippedOrFailed     int      `json:"skipped_or_failed"`
	OpportunitiesSaved  int      `json:"opportunities_saved"`
}

// WebsiteHealthSummary combines latest crawl, audit, and PageSpeed observations without fabricating metrics.
type WebsiteHealthSummary struct {
	SiteID           uint64                    `json:"site_id"`
	LatestCrawl      *db.CrawlRunRecord        `json:"latest_crawl,omitempty"`
	LatestAudit      *db.SEOAuditRunRecord     `json:"latest_audit,omitempty"`
	LatestMobile     *db.PageSpeedAuditRecord  `json:"latest_mobile_psi,omitempty"`
	LatestDesktop    *db.PageSpeedAuditRecord  `json:"latest_desktop_psi,omitempty"`
	TopOpportunities []db.SEOOpportunityRecord `json:"top_opportunities"`
}

// Engine synthesizes crawler, technical audit, Search Console keyword, PageSpeed, and public competitor intelligence.
type Engine struct {
	store          db.Store
	policyOverride func() crawler.SecurityPolicy
}

// NewEngine builds the deterministic unified SEO intelligence engine.
func NewEngine(store db.Store) *Engine {
	return &Engine{store: store}
}

// WithCompetitorPolicyForTest overrides the public SSRF policy strictly inside automated tests.
func (e *Engine) WithCompetitorPolicyForTest(fn func() crawler.SecurityPolicy) *Engine {
	e.policyOverride = fn
	return e
}

// RefreshSiteOpportunities aggregates open technical issues, keyword opportunities, and PageSpeed diagnostics
// into prioritized, deduplicated seo_opportunities with transparent score inputs.
func (e *Engine) RefreshSiteOpportunities(ctx context.Context, siteID uint64) (RefreshSummary, error) {
	openIssues, _, err := e.store.ListSEOFindings(ctx, db.SEOFindingFilter{SiteID: siteID, Status: "open", Limit: 200})
	if err != nil {
		return RefreshSummary{}, err
	}
	kwOpps, _, err := e.store.ListKeywordOpportunities(ctx, db.KeywordOppFilter{SiteID: siteID, Status: "open", Limit: 100})
	if err != nil {
		return RefreshSummary{}, err
	}
	psiAudits, _, err := e.store.ListPageSpeedAudits(ctx, siteID, "", "", 20, 0)
	if err != nil {
		return RefreshSummary{}, err
	}

	var unified []db.SEOOpportunityInput

	// 1. Group open technical SEO findings by rule_code so priority list stays actionable, not flooded.
	groupedIssues := map[string][]db.SEOFindingRecord{}
	for _, iss := range openIssues {
		groupedIssues[iss.RuleCode] = append(groupedIssues[iss.RuleCode], iss)
	}
	var ruleCodes []string
	for rc := range groupedIssues {
		ruleCodes = append(ruleCodes, rc)
	}
	sort.Strings(ruleCodes)

	for _, rc := range ruleCodes {
		grp := groupedIssues[rc]
		sample := grp[0]
		urls := make([]string, 0, len(grp))
		findingIDs := make([]uint64, 0, len(grp))
		var avgConf float64
		for _, item := range grp {
			findingIDs = append(findingIDs, item.ID)
			avgConf += item.Confidence
			if len(urls) < 10 && item.AffectedURL != "" {
				urls = append(urls, item.AffectedURL)
			}
		}
		avgConf /= float64(len(grp))

		sevWeight := severityScoreWeight(sample.Severity)
		breadth := math.Min(18.0, math.Log2(float64(len(grp)+1))*6.0)
		effort := effortForRule(rc)
		effortBonus := effortFactor(effort)
		score := math.Min(100, math.Round((sevWeight+breadth+effortBonus)*avgConf*10)/10)

		kind := sample.MeasurementKind
		if kind == "" {
			kind = "observed"
		}
		scoreInputs, _ := json.Marshal(map[string]any{
			"source":          "technical_audit",
			"rule_code":       rc,
			"severity_weight": sevWeight,
			"breadth_bonus":   math.Round(breadth*10) / 10,
			"effort_factor":   effortBonus,
			"confidence":      math.Round(avgConf*100) / 100,
			"affected_count":  len(grp),
		})
		affectedJSON, _ := json.Marshal(urls)
		relatedJSON, _ := json.Marshal(findingIDs)

		unified = append(unified, db.SEOOpportunityInput{
			OpportunityKey:      crypto.HashTokenSHA256(fmt.Sprintf("%d|tech|%s", siteID, rc)),
			Category:            "technical_" + sample.Category,
			Title:               fmt.Sprintf("%s (%d affected)", sample.Title, len(grp)),
			Description:         sample.Explanation,
			Evidence:            sample.Evidence,
			AffectedPagesJSON:   string(affectedJSON),
			ExpectedBenefit:     fmt.Sprintf("Resolves %d %s-severity %s issue(s) verified from site crawl", len(grp), sample.Severity, sample.Category),
			Confidence:          math.Round(avgConf*100) / 100,
			PriorityLevel:       sample.Severity,
			PriorityScore:       score,
			ScoreInputsJSON:     string(scoreInputs),
			EstimatedEffort:     effort,
			MeasurementKind:     kind,
			RecommendedAction:   sample.Recommendation,
			RelatedFindingsJSON: string(relatedJSON),
		})
	}

	// 2. Include top Keyword Intelligence opportunities transparently.
	kwLimit := len(kwOpps)
	if kwLimit > 25 {
		kwLimit = 25
	}
	for i := 0; i < kwLimit; i++ {
		kw := kwOpps[i]
		prioLevel := scoreToPriorityLevel(kw.OpportunityScore)
		kind := "calculated"
		if kw.IsEstimate {
			kind = "estimated"
		}
		affectedJSON, _ := json.Marshal(nonEmptySlice(kw.AssociatedPageURL))
		scoreInputs, _ := json.Marshal(map[string]any{
			"source":           "keyword_intelligence",
			"opportunity_type": kw.OpportunityType,
			"raw_kw_score":     kw.OpportunityScore,
			"confidence":       kw.Confidence,
			"gsc_impressions":  kw.Impressions,
			"gsc_clicks":       kw.Clicks,
		})

		unified = append(unified, db.SEOOpportunityInput{
			OpportunityKey:    crypto.HashTokenSHA256(fmt.Sprintf("%d|kw|%s|%s", siteID, kw.OpportunityType, strings.ToLower(kw.QueryText))),
			Category:          "keyword_" + kw.OpportunityType,
			Title:             fmt.Sprintf("Keyword [%s]: %q", kw.OpportunityType, kw.QueryText),
			Description:       kw.Evidence,
			Evidence:          fmt.Sprintf("GSC 28d: imp=%d, clicks=%d, ctr=%.2f%%, pos=%.1f | intent=%s", kw.Impressions, kw.Clicks, kw.CTR*100, kw.AvgPosition, kw.SearchIntent),
			AffectedPagesJSON: string(affectedJSON),
			ExpectedBenefit:   fmt.Sprintf("Captures existing organic search demand for %s (scored from verified GSC & crawl data)", safePillarName(kw.ServicePillarName)),
			Confidence:        kw.Confidence,
			PriorityLevel:     prioLevel,
			PriorityScore:     kw.OpportunityScore,
			ScoreInputsJSON:   string(scoreInputs),
			EstimatedEffort:   kw.EstimatedEffort,
			MeasurementKind:   kind,
			RecommendedAction: kw.RecommendedAction,
		})
	}

	// 3. Include PageSpeed Insights v5 diagnostics for latest mobile/desktop runs.
	psiCount := 0
	seenPSI := map[string]bool{}
	for _, psi := range psiAudits {
		if psi.Status != "completed" {
			continue
		}
		k := psi.PageURL + "|" + psi.Strategy
		if seenPSI[k] {
			continue
		}
		seenPSI[k] = true

		perfLow := psi.PerformanceScore != nil && *psi.PerformanceScore < 75
		lcpHigh := psi.LabLCPMS != nil && *psi.LabLCPMS > 2500
		clsHigh := psi.LabCLS != nil && *psi.LabCLS > 0.1
		if !perfLow && !lcpHigh && !clsHigh {
			continue
		}
		psiCount++

		prioScore := 62.0
		prioLevel := "medium"
		if psi.PerformanceScore != nil && *psi.PerformanceScore < 50 {
			prioScore = 78.0
			prioLevel = "high"
		}
		affectedJSON, _ := json.Marshal([]string{psi.PageURL})
		scoreInputs, _ := json.Marshal(map[string]any{
			"source":            "pagespeed_insights_v5_lab",
			"strategy":          psi.Strategy,
			"performance_score": psi.PerformanceScore,
			"lab_lcp_ms":        psi.LabLCPMS,
			"lab_cls":           psi.LabCLS,
			"field_available":   psi.FieldAvailable,
		})

		unified = append(unified, db.SEOOpportunityInput{
			OpportunityKey:    crypto.HashTokenSHA256(fmt.Sprintf("%d|psi|%s|%s", siteID, psi.Strategy, psi.PageURL)),
			Category:          "pagespeed_" + psi.Strategy,
			Title:             fmt.Sprintf("Optimize %s Core Web Vitals & Lighthouse Lab Metrics (%s)", psi.Strategy, psi.PageURL),
			Description:       "Lighthouse lab telemetry indicates elevated LCP, CLS, or sub-75 lab performance.",
			Evidence:          fmt.Sprintf("PSI v5 (%s lab): perf=%v, lcp_ms=%v, cls=%v, field_available=%v", psi.Strategy, derefU16(psi.PerformanceScore), derefU32(psi.LabLCPMS), derefF64(psi.LabCLS), psi.FieldAvailable),
			AffectedPagesJSON: string(affectedJSON),
			ExpectedBenefit:   "Improves real-user responsiveness and loading stability (lab score itself is diagnostic rather than a direct ranking rule).",
			Confidence:        0.9,
			PriorityLevel:     prioLevel,
			PriorityScore:     prioScore,
			ScoreInputsJSON:   string(scoreInputs),
			EstimatedEffort:   "medium",
			MeasurementKind:   "observed",
			RecommendedAction: "Review top PSI v5 opportunities (render-blocking assets, image sizing, server response time) and re-audit after deployment.",
		})
	}

	// 4. Competitor service-pillar coverage gap comparisons against crawled pages.
	compGapCount := 0
	if comps, cErr := e.store.ListCompetitorSnapshots(ctx, siteID, 25); cErr == nil && len(comps) > 0 {
		pillars, _ := e.store.ListServicePillars(ctx)
		var crawledPages []db.CrawledPageRecord
		if latestCrawl, lcErr := e.store.GetLatestCompletedCrawlRun(ctx, siteID); lcErr == nil {
			crawledPages, _, _ = e.store.ListCrawledPages(ctx, latestCrawl.ID, "", "", 200, 0)
		}

		// Map each pillar to competitor domains covering it strongly.
		pillarCompetitors := map[string][]string{}
		for _, cp := range comps {
			var matched []string
			if json.Unmarshal([]byte(cp.MatchedPillarsJSON), &matched) != nil {
				continue
			}
			for _, m := range matched {
				pillarCompetitors[m] = appendUniqueStr(pillarCompetitors[m], cp.CompetitorDomain)
			}
		}

		for _, p := range pillars {
			domains := pillarCompetitors[p.Name]
			if len(domains) == 0 {
				continue
			}
			strongPage, matchedPageURL := findSiteCoverageForPillar(crawledPages, p)
			if strongPage {
				continue
			}
			compGapCount++
			targetPages := []string{}
			if matchedPageURL != "" {
				targetPages = append(targetPages, matchedPageURL)
			}
			affectedJSON, _ := json.Marshal(targetPages)
			scoreInputs, _ := json.Marshal(map[string]any{
				"source":              "competitor_pillar_gap",
				"service_pillar":      p.Name,
				"competitor_count":    len(domains),
				"competitor_domains":  domains,
				"existing_page_match": matchedPageURL,
			})
			unified = append(unified, db.SEOOpportunityInput{
				OpportunityKey:    crypto.HashTokenSHA256(fmt.Sprintf("%d|comp_gap|%s", siteID, p.Slug)),
				Category:          "competitor_content_gap",
				Title:             fmt.Sprintf("Strengthen %s content & metadata vs competitors (%s)", p.Name, strings.Join(domains, ", ")),
				Description:       fmt.Sprintf("Verified competitor pages (%s) highlight %s prominently while the site lacks deep, meta-complete coverage on a dedicated page.", strings.Join(domains, ", "), p.Name),
				Evidence:          fmt.Sprintf("%d analyzed competitor(s) cover %q; existing page match: %q", len(domains), p.Name, matchedPageURL),
				AffectedPagesJSON: string(affectedJSON),
				ExpectedBenefit:   fmt.Sprintf("Closes factual service visibility gap for %s searches without copying competitor text.", p.Name),
				Confidence:        0.84,
				PriorityLevel:     "medium",
				PriorityScore:     71.5,
				ScoreInputsJSON:   string(scoreInputs),
				EstimatedEffort:   "low",
				MeasurementKind:   "observed",
				RecommendedAction: fmt.Sprintf("Clarify factual service overview, FAQ, and meta description for %s on %s.", p.Name, safeFallbackRoute(matchedPageURL, "/services/"+p.Slug)),
			})
		}
	}

	if err := e.store.SaveSEOOpportunities(ctx, siteID, unified); err != nil {
		return RefreshSummary{}, err
	}
	return RefreshSummary{
		SiteID:             siteID,
		OpportunitiesSaved: len(unified),
		TechnicalInputs:    len(ruleCodes),
		KeywordInputs:      kwLimit,
		PageSpeedInputs:    psiCount,
		CompetitorGapInput: compGapCount,
	}, nil
}

// GetWebsiteHealth combines actual latest crawl, technical audit, PageSpeed runs, and top unified opportunities.
func (e *Engine) GetWebsiteHealth(ctx context.Context, siteID uint64) (WebsiteHealthSummary, error) {
	summary := WebsiteHealthSummary{SiteID: siteID, TopOpportunities: []db.SEOOpportunityRecord{}}
	if c, err := e.store.GetLatestCompletedCrawlRun(ctx, siteID); err == nil {
		summary.LatestCrawl = &c
	}
	if a, err := e.store.GetLatestSEOAuditRun(ctx, siteID); err == nil {
		summary.LatestAudit = &a
	}
	if mobs, _, err := e.store.ListPageSpeedAudits(ctx, siteID, "", "mobile", 1, 0); err == nil && len(mobs) > 0 {
		summary.LatestMobile = &mobs[0]
	}
	if desks, _, err := e.store.ListPageSpeedAudits(ctx, siteID, "", "desktop", 1, 0); err == nil && len(desks) > 0 {
		summary.LatestDesktop = &desks[0]
	}
	if opps, _, err := e.store.ListSEOOpportunities(ctx, db.SEOOpportunityFilter{SiteID: siteID, Status: "open", Limit: 10}); err == nil {
		summary.TopOpportunities = opps
	}
	return summary, nil
}

// AnalyzePublicCompetitor fetches an authorized public competitor URL using the strict SSRF-safe fetcher
// and compares visible page headings/topics against Macwell Technologies' service pillars.
func (e *Engine) AnalyzePublicCompetitor(ctx context.Context, siteID uint64, rawURL string) (db.CompetitorSnapshotRecord, error) {
	policy := crawler.NewPublicFetchPolicy()
	if e.policyOverride != nil {
		policy = e.policyOverride()
	}
	fetcher := crawler.NewSafeFetcher(policy, crawler.DefaultUserAgent)
	out, err := fetcher.Fetch(ctx, rawURL, "text/html", "application/xhtml+xml")
	if err != nil && out.StatusCode == 0 {
		return db.CompetitorSnapshotRecord{}, err
	}

	parsed, _ := url.Parse(out.FinalURL)
	if parsed == nil {
		parsed, _ = url.Parse(rawURL)
	}
	domain := ""
	if parsed != nil {
		domain = strings.ToLower(parsed.Hostname())
	}

	allowed := map[string]struct{}{domain: {}}
	analysis := crawler.AnalyzeHTML(out.FinalURL, out.Body, allowed)

	pillars, _ := e.store.ListServicePillars(ctx)
	combined := strings.ToLower(analysis.Title + " " + analysis.MetaDescription + " " + strings.Join(analysis.H1Texts, " ") + " " + strings.Join(analysis.H2Texts, " "))
	var matched []string
	for _, p := range pillars {
		if strings.Contains(combined, strings.ToLower(p.Name)) || strings.Contains(combined, strings.ReplaceAll(p.Slug, "-", " ")) {
			matched = append(matched, p.Name)
		}
	}

	headingsJSON, _ := json.Marshal(map[string]any{"h1": analysis.H1Texts, "h2": analysis.H2Texts})
	matchedJSON, _ := json.Marshal(matched)

	notes := fmt.Sprintf("Extracted %d words, %d H1(s), %d H2(s) from public HTML. Matches %d Macwell service topic(s).",
		analysis.WordCount, len(analysis.H1Texts), len(analysis.H2Texts), len(matched))

	statusCode := uint16(0)
	if out.StatusCode > 0 && out.StatusCode <= 65535 {
		statusCode = uint16(out.StatusCode) // #nosec G115 -- clamped 0..65535
	}
	wordCount := uint32(0)
	if analysis.WordCount > 0 {
		if analysis.WordCount > 10_000_000 {
			wordCount = 10_000_000
		} else {
			wordCount = uint32(analysis.WordCount) // #nosec G115 -- clamped 0..10M
		}
	}

	return e.store.UpsertCompetitorSnapshot(ctx, db.CompetitorSnapshotRecord{
		SiteID:             siteID,
		CompetitorURL:      out.FinalURL,
		CompetitorDomain:   domain,
		StatusCode:         statusCode,
		Title:              analysis.Title,
		MetaDescription:    analysis.MetaDescription,
		H1Text:             firstString(analysis.H1Texts),
		HeadingsJSON:       string(headingsJSON),
		WordCount:          wordCount,
		MatchedPillarsJSON: string(matchedJSON),
		GapNotes:           notes,
	})
}

// DiscoverAndAnalyzeCompetitors discovers public software engineering / SaaS competitors
// safely (without SERP scraping) via configured watchlists and optional AI discovery,
// verifies every URL via SSRF-safe live HTTP fetch, and updates competitor gap opportunities.
func (e *Engine) DiscoverAndAnalyzeCompetitors(ctx context.Context, site db.SiteRecord, llmClient *llm.Client, maxNew int) (DiscoveryResult, error) {
	if maxNew <= 0 || maxNew > 8 {
		maxNew = 5
	}
	res := DiscoveryResult{SiteID: site.ID}
	existing, _ := e.store.ListCompetitorSnapshots(ctx, site.ID, 25)
	candidates := make([]string, 0, len(existing)+maxNew)
	seen := map[string]bool{}
	for _, cp := range existing {
		if cp.CompetitorURL != "" && !seen[cp.CompetitorURL] {
			seen[cp.CompetitorURL] = true
			candidates = append(candidates, cp.CompetitorURL)
		}
	}

	if llmClient != nil && llmClient.IsConfigured() {
		pillars, _ := e.store.ListServicePillars(ctx)
		var pNames []string
		for _, p := range pillars {
			pNames = append(pNames, p.Name)
		}
		sid := site.ID
		prompt := fmt.Sprintf(`List up to %d real, publicly accessible B2B custom software, web/mobile app, CRM, and SaaS development agencies competing in India/international markets. Return STRICTLY a JSON array of HTTPS homepage URLs (example: ["https://example.com"]), excluding %s, social media, and directories.`, maxNew, site.Domain)
		input := fmt.Sprintf("Target Site: %s\nService Pillars: %s\nAlready Tracked: %s",
			site.BaseURL, strings.Join(pNames, ", "), strings.Join(candidates, ", "))
		if aiRes, err := llmClient.AnalyzeUntrustedSEOData(ctx, &sid, "competitor_discovery", prompt, input); err == nil {
			raw := strings.TrimSpace(aiRes.Content)
			raw = strings.TrimPrefix(raw, "```json")
			raw = strings.TrimPrefix(raw, "```")
			raw = strings.TrimSuffix(raw, "```")
			var urls []string
			if json.Unmarshal([]byte(strings.TrimSpace(raw)), &urls) == nil {
				for _, uStr := range urls {
					parsed, pErr := url.Parse(strings.TrimSpace(uStr))
					if pErr != nil || parsed.Scheme != "https" || parsed.Host == "" {
						continue
					}
					host := strings.ToLower(parsed.Hostname())
					if strings.Contains(host, strings.ToLower(site.Domain)) || isNonCompetitorHost(host) {
						continue
					}
					cleanURL := "https://" + parsed.Host + "/"
					if !seen[cleanURL] {
						seen[cleanURL] = true
						candidates = append(candidates, cleanURL)
					}
				}
			}
		}
	}

	for _, cURL := range candidates {
		snap, err := e.AnalyzePublicCompetitor(ctx, site.ID, cURL)
		if err != nil {
			res.SkippedOrFailed++
			continue
		}
		res.CompetitorsAnalyzed++
		res.DiscoveredDomains = appendUniqueStr(res.DiscoveredDomains, snap.CompetitorDomain)
	}

	refSummary, _ := e.RefreshSiteOpportunities(ctx, site.ID)
	res.OpportunitiesSaved = refSummary.OpportunitiesSaved
	return res, nil
}

func appendUniqueStr(slice []string, val string) []string {
	if val == "" {
		return slice
	}
	for _, item := range slice {
		if strings.EqualFold(item, val) {
			return slice
		}
	}
	return append(slice, val)
}

func findSiteCoverageForPillar(pages []db.CrawledPageRecord, pillar db.ServicePillarRecord) (strong bool, bestURL string) {
	if len(pages) == 0 {
		return false, ""
	}
	slugToken := strings.ToLower(pillar.Slug)
	nameToken := strings.ToLower(pillar.Name)
	for _, pg := range pages {
		combined := strings.ToLower(pg.URL + " " + pg.Title + " " + pg.H1Text)
		if strings.Contains(combined, slugToken) || strings.Contains(combined, nameToken) {
			if bestURL == "" {
				bestURL = pg.URL
			}
			if pg.WordCount >= 250 && strings.TrimSpace(pg.MetaDescription) != "" && strings.TrimSpace(pg.Title) != "" {
				return true, pg.URL
			}
		}
	}
	return false, bestURL
}

func safeFallbackRoute(matchedURL, def string) string {
	if strings.TrimSpace(matchedURL) != "" {
		return matchedURL
	}
	return def
}

func isNonCompetitorHost(host string) bool {
	for _, skip := range []string{"google.", "linkedin.", "facebook.", "twitter.", "x.com", "github.com", "youtube.com", "wikipedia.org", "clutch.co", "goodfirms.co", "g2.com"} {
		if strings.Contains(host, skip) {
			return true
		}
	}
	return false
}

func severityScoreWeight(sev string) float64 {
	switch sev {
	case "critical":
		return 65
	case "high":
		return 50
	case "medium":
		return 34
	case "low":
		return 18
	default:
		return 8
	}
}

func effortForRule(rule string) string {
	switch {
	case strings.HasPrefix(rule, "META_"), strings.HasPrefix(rule, "IMG_MISSING_ALT"), strings.HasPrefix(rule, "IDX_MISSING_CANONICAL"), strings.HasPrefix(rule, "MOBILE_"):
		return "low"
	case strings.HasPrefix(rule, "PERF_"), strings.HasPrefix(rule, "CONTENT_THIN"), strings.HasPrefix(rule, "CONTENT_DUPLICATE"):
		return "high"
	default:
		return "medium"
	}
}

func effortFactor(effort string) float64 {
	switch effort {
	case "low":
		return 18
	case "medium":
		return 10
	default:
		return 4
	}
}

func scoreToPriorityLevel(score float64) string {
	switch {
	case score >= 75:
		return "high"
	case score >= 45:
		return "medium"
	default:
		return "low"
	}
}

func nonEmptySlice(s string) []string {
	if strings.TrimSpace(s) == "" {
		return []string{}
	}
	return []string{s}
}

func safePillarName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "core target services"
	}
	return name
}

func firstString(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

func derefU16(p *uint16) any {
	if p == nil {
		return nil
	}
	return *p
}

func derefU32(p *uint32) any {
	if p == nil {
		return nil
	}
	return *p
}

func derefF64(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
