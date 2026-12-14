package crawler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

const (
	DefaultMaxPages    uint32 = 250
	DefaultMaxDepth    uint8  = 4
	DefaultDelayMS     uint32 = 500
	DefaultConcurrency uint8  = 2
	maxAllowedPages    uint32 = 1000
	maxAllowedDepth    uint8  = 8
	maxAllowedConcur   uint8  = 4
	softHeapCeiling           = 420 << 20 // 420 MiB heap soft ceiling for VPS backpressure
)

// CrawlOptions configures one site crawl run.
type CrawlOptions struct {
	MaxPages         uint32
	MaxDepth         uint8
	DelayMS          uint32
	Concurrency      uint8
	RespectRobotsTxt *bool
	Incremental      bool
	TriggerType      string
	CreatedBy        *uint64
}

// RunMetadata stores actual observed robots/sitemap summary inside crawl_runs.config_json.
type RunMetadata struct {
	RobotsFound           bool     `json:"robots_found"`
	RobotsStatusCode      int      `json:"robots_status_code"`
	RobotsCrawlDelayMS    int64    `json:"robots_crawl_delay_ms"`
	RobotsDisallowedCount int      `json:"robots_disallowed_count"`
	SitemapFound          bool     `json:"sitemap_found"`
	SitemapURLs           []string `json:"sitemap_urls,omitempty"`
	AuthorizedHosts       []string `json:"authorized_hosts"`
	Incremental           bool     `json:"incremental"`
}

// Service manages safe SSRF-protected persistent website crawls.
type Service struct {
	store          db.Store
	log            *slog.Logger
	userAgent      string
	policyOverride func(hosts []string) SecurityPolicy
	onCompleted    func(ctx context.Context, siteID, crawlRunID uint64)

	mu      sync.Mutex
	active  map[uint64]context.CancelFunc
	semLock sync.Mutex
}

// NewService constructs a crawler Service backed by db.Store.
func NewService(store db.Store, log *slog.Logger) *Service {
	return &Service{
		store:     store,
		log:       log,
		userAgent: DefaultUserAgent,
		active:    make(map[uint64]context.CancelFunc),
	}
}

// SetOnCompleted registers an optional hook invoked automatically when a crawl completes cleanly.
func (s *Service) SetOnCompleted(fn func(ctx context.Context, siteID, crawlRunID uint64)) {
	s.onCompleted = fn
}

// WithPolicyOverrideForTest swaps policy creation strictly inside automated Go tests.
func (s *Service) WithPolicyOverrideForTest(fn func(hosts []string) SecurityPolicy) *Service {
	s.policyOverride = fn
	return s
}

func (s *Service) buildPolicy(hosts []string) SecurityPolicy {
	if s.policyOverride != nil {
		return s.policyOverride(hosts)
	}
	return NewSitePolicy(hosts)
}

// StartCrawlAsync persists a queued crawl_run and executes it asynchronously on a bounded background context.
func (s *Service) StartCrawlAsync(ctx context.Context, site db.SiteRecord, opts CrawlOptions) (db.CrawlRunRecord, error) {
	run, err := s.createPreparedRun(ctx, site, opts)
	if err != nil {
		return db.CrawlRunRecord{}, err
	}

	bgCtx, cancel := context.WithCancel(context.Background())
	s.registerActive(run.ID, cancel)

	go func() {
		defer s.unregisterActive(run.ID)
		defer cancel()
		_ = s.runPreparedCrawl(bgCtx, site, run)
	}()

	return run, nil
}

// ExecuteCrawlSync creates and executes a crawl synchronously (useful for deterministic tests and Phase 5 agent runs).
func (s *Service) ExecuteCrawlSync(ctx context.Context, site db.SiteRecord, opts CrawlOptions) (db.CrawlRunRecord, error) {
	run, err := s.createPreparedRun(ctx, site, opts)
	if err != nil {
		return db.CrawlRunRecord{}, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.registerActive(run.ID, cancel)
	defer s.unregisterActive(run.ID)
	defer cancel()

	if err := s.runPreparedCrawl(runCtx, site, run); err != nil {
		return run, err
	}
	return s.store.GetCrawlRun(ctx, run.ID)
}

// CancelCrawl stops an in-flight crawl both via database flag and in-memory context cancellation.
func (s *Service) CancelCrawl(ctx context.Context, runID uint64) error {
	if err := s.store.RequestCancelCrawlRun(ctx, runID); err != nil {
		return err
	}
	s.mu.Lock()
	cancel, ok := s.active[runID]
	s.mu.Unlock()
	if ok {
		cancel()
	}
	return nil
}

func (s *Service) registerActive(runID uint64, cancel context.CancelFunc) {
	s.mu.Lock()
	s.active[runID] = cancel
	s.mu.Unlock()
}

func (s *Service) unregisterActive(runID uint64) {
	s.mu.Lock()
	delete(s.active, runID)
	s.mu.Unlock()
}

func (s *Service) createPreparedRun(ctx context.Context, site db.SiteRecord, opts CrawlOptions) (db.CrawlRunRecord, error) {
	maxPages := opts.MaxPages
	if maxPages == 0 {
		if site.MaxCrawlPages > 0 {
			maxPages = site.MaxCrawlPages
		} else {
			maxPages = DefaultMaxPages
		}
	}
	if maxPages > maxAllowedPages {
		maxPages = maxAllowedPages
	}

	maxDepth := opts.MaxDepth
	if maxDepth == 0 {
		maxDepth = DefaultMaxDepth
	}
	if maxDepth > maxAllowedDepth {
		maxDepth = maxAllowedDepth
	}

	delayMS := opts.DelayMS
	if delayMS == 0 {
		if site.CrawlDelayMS > 0 {
			delayMS = site.CrawlDelayMS
		} else {
			delayMS = DefaultDelayMS
		}
	}
	if delayMS < 100 && s.policyOverride == nil {
		delayMS = 100
	}

	concurrency := opts.Concurrency
	if concurrency == 0 {
		concurrency = DefaultConcurrency
	}
	if concurrency > maxAllowedConcur {
		concurrency = maxAllowedConcur
	}

	respectRobots := site.RespectRobotsTxt
	if opts.RespectRobotsTxt != nil {
		respectRobots = *opts.RespectRobotsTxt
	}

	trigger := opts.TriggerType
	if trigger == "" {
		trigger = "manual"
	}

	metaBytes, _ := json.Marshal(RunMetadata{
		AuthorizedHosts: authorizedHostsForSite(site),
		Incremental:     opts.Incremental,
	})

	return s.store.CreateCrawlRun(ctx, db.CrawlRunInput{
		SiteID:        site.ID,
		TriggerType:   trigger,
		RobotsChecked: respectRobots,
		MaxPages:      maxPages,
		MaxDepth:      maxDepth,
		DelayMS:       delayMS,
		Concurrency:   concurrency,
		ConfigJSON:    string(metaBytes),
		CreatedBy:     opts.CreatedBy,
	})
}

func authorizedHostsForSite(site db.SiteRecord) []string {
	hosts := map[string]struct{}{}
	add := func(h string) {
		norm := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
		if norm == "" {
			return
		}
		hosts[norm] = struct{}{}
		if strings.HasPrefix(norm, "www.") {
			hosts[strings.TrimPrefix(norm, "www.")] = struct{}{}
		} else if norm != "127.0.0.1" && norm != "localhost" {
			hosts["www."+norm] = struct{}{}
		}
	}
	add(site.Domain)
	if u, err := url.Parse(site.BaseURL); err == nil {
		add(u.Hostname())
	}
	out := make([]string, 0, len(hosts))
	for h := range hosts {
		out = append(out, h)
	}
	return out
}

func (s *Service) runPreparedCrawl(ctx context.Context, site db.SiteRecord, run db.CrawlRunRecord) error {
	// Use a persistence context derived from ctx that won't abort partial DB writes on cancellation.
	persistCtx := context.WithoutCancel(ctx)
	startTime := time.Now().UTC()
	allowedList := authorizedHostsForSite(site)
	policy := s.buildPolicy(allowedList)
	allowedMap := make(map[string]struct{}, len(allowedList))
	for _, h := range allowedList {
		allowedMap[h] = struct{}{}
	}
	fetcher := NewSafeFetcher(policy, s.userAgent)

	_ = s.store.UpdateCrawlRunProgress(ctx, run.ID, "running", 0, 0, 0, 0, 0, "", &startTime, nil)

	// 1. Fetch and parse robots.txt safely.
	var meta RunMetadata
	if run.ConfigJSON != "" {
		_ = json.Unmarshal([]byte(run.ConfigJSON), &meta)
	}
	meta.AuthorizedHosts = allowedList

	var robots RobotsPolicy
	seedBase := strings.TrimRight(site.BaseURL, "/")
	if normBase, _, err := NormalizeURL(seedBase, true); err == nil {
		seedBase = strings.TrimRight(normBase, "/")
	}

	robotsURL := seedBase + "/robots.txt"
	if robOut, rErr := fetcher.Fetch(ctx, robotsURL, "text/plain", "text/html"); rErr == nil {
		meta.RobotsStatusCode = robOut.StatusCode
		if robOut.StatusCode >= 200 && robOut.StatusCode < 300 {
			robots = ParseRobotsTxt(robOut.Body, s.userAgent)
			robots.StatusCode = robOut.StatusCode
			meta.RobotsFound = true
			if robots.CrawlDelay > 0 {
				meta.RobotsCrawlDelayMS = robots.CrawlDelay.Milliseconds()
			}
		}
	}

	// 2. Discover sitemap URLs safely.
	sitemapURLs, sitemapFound := DiscoverSitemapURLs(ctx, fetcher, robots.Sitemaps, seedBase, allowedMap)
	meta.SitemapFound = sitemapFound
	sitemapSet := make(map[string]struct{}, len(sitemapURLs))
	for _, u := range sitemapURLs {
		sitemapSet[u] = struct{}{}
	}
	if len(sitemapURLs) <= 50 {
		meta.SitemapURLs = sitemapURLs
	}
	if cfgBytes, mErr := json.Marshal(meta); mErr == nil {
		_ = s.store.UpdateCrawlRunConfig(persistCtx, run.ID, string(cfgBytes))
	}

	// 3. Seed persistent frontier queue cleanly.
	seedItems := []db.CrawlQueueItemInput{}
	if rootNorm, _, err := NormalizeURL(site.BaseURL, true); err == nil {
		seedItems = append(seedItems, db.CrawlQueueItemInput{URL: rootNorm, Depth: 0, SourceType: "seed"})
	}
	for _, su := range sitemapURLs {
		if len(seedItems) >= int(run.MaxPages)*2 {
			break
		}
		seedItems = append(seedItems, db.CrawlQueueItemInput{URL: su, Depth: 1, SourceType: "sitemap"})
	}
	if err := s.store.EnqueueCrawlURLs(ctx, run.ID, seedItems); err != nil {
		fin := time.Now().UTC()
		_ = s.store.UpdateCrawlRunProgress(persistCtx, run.ID, "failed", 0, 0, 0, uint32(len(sitemapURLs)), 0, err.Error(), nil, &fin) // #nosec G115 -- bounded length
		return err
	}

	effectiveDelay := time.Duration(run.DelayMS) * time.Millisecond
	if run.RobotsChecked && robots.CrawlDelay > effectiveDelay {
		effectiveDelay = robots.CrawlDelay
	}

	var (
		crawledCount   atomic.Uint32
		discoveredCnt  atomic.Uint32
		failedCount    atomic.Uint32
		robotsDisCnt   atomic.Int64
		pressureStops  atomic.Int32
		rateMu         sync.Mutex
		nextAllowedReq time.Time
	)
	discoveredCnt.Store(uint32(len(seedItems))) // #nosec G115 -- bounded seedItems

	waitPacing := func(wctx context.Context) error {
		if effectiveDelay <= 0 {
			return nil
		}
		rateMu.Lock()
		now := time.Now()
		wait := time.Duration(0)
		if now.Before(nextAllowedReq) {
			wait = nextAllowedReq.Sub(now)
		}
		target := now.Add(wait).Add(effectiveDelay)
		nextAllowedReq = target
		rateMu.Unlock()

		if wait <= 0 {
			return nil
		}
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-wctx.Done():
			return wctx.Err()
		case <-t.C:
			return nil
		}
	}

	backOffHost := func(d time.Duration) {
		rateMu.Lock()
		candidate := time.Now().Add(d)
		if candidate.After(nextAllowedReq) {
			nextAllowedReq = candidate
		}
		rateMu.Unlock()
	}

	// Sequential-friendly or bounded worker loop claiming small batches from DB.
	workers := int(run.Concurrency)
	if workers < 1 {
		workers = 1
	}

	cancelled := false
	for crawledCount.Load() < run.MaxPages {
		if ctx.Err() != nil {
			cancelled = true
			break
		}
		if reqCancel, err := s.store.IsCrawlCancelRequested(ctx, run.ID); err == nil && reqCancel {
			cancelled = true
			break
		}
		if pressureStops.Load() >= 3 {
			break
		}

		// Memory backpressure check to stay well below VPS RAM targets.
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		if ms.HeapAlloc > softHeapCeiling {
			runtime.GC()
			time.Sleep(250 * time.Millisecond)
		}

		remaining := int(run.MaxPages - crawledCount.Load())
		batchSize := workers * 2
		if batchSize > remaining {
			batchSize = remaining
		}
		items, err := s.store.ClaimNextCrawlURLs(ctx, run.ID, batchSize)
		if err != nil {
			fin := time.Now().UTC()
			_ = s.store.UpdateCrawlRunProgress(persistCtx, run.ID, "failed",
				crawledCount.Load(), discoveredCnt.Load(), failedCount.Load(), uint32(len(sitemapURLs)), 0, err.Error(), nil, &fin) // #nosec G115 -- bounded length
			return err
		}
		if len(items) == 0 {
			break
		}

		ch := make(chan db.CrawlQueueRecord, len(items))
		for _, item := range items {
			ch <- item
		}
		close(ch)

		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for qItem := range ch {
					if ctx.Err() != nil || crawledCount.Load() >= run.MaxPages {
						_ = s.store.MarkCrawlQueueURL(persistCtx, qItem.ID, "skipped", "stopped or limit reached")
						continue
					}
					if qItem.Depth > run.MaxDepth {
						_ = s.store.MarkCrawlQueueURL(persistCtx, qItem.ID, "skipped", "exceeded max_depth")
						continue
					}
					if run.RobotsChecked && robots.Found && !robots.Allows(qItem.URL) {
						robotsDisCnt.Add(1)
						_ = s.store.MarkCrawlQueueURL(persistCtx, qItem.ID, "skipped", "disallowed by robots.txt")
						continue
					}
					if err := waitPacing(ctx); err != nil {
						_ = s.store.MarkCrawlQueueURL(persistCtx, qItem.ID, "skipped", "cancelled")
						continue
					}

					out, fetchErr := fetcher.Fetch(ctx, qItem.URL, "text/html", "application/xhtml+xml")
					if fetchErr == nil && (out.StatusCode == http.StatusTooManyRequests || out.StatusCode == http.StatusServiceUnavailable) {
						waitDur := parseRetryAfter(out.RetryAfter, 3*time.Second)
						backOffHost(waitDur)
						pressureStops.Add(1)
						select {
						case <-ctx.Done():
						case <-time.After(waitDur):
						}
						out, fetchErr = fetcher.Fetch(ctx, qItem.URL, "text/html", "application/xhtml+xml")
					}

					if fetchErr != nil && out.StatusCode == 0 {
						failedCount.Add(1)
						errLabel := fetchErr.Error()
						_ = s.store.MarkCrawlQueueURL(persistCtx, qItem.ID, "failed", errLabel)
						headersMeta, _ := json.Marshal(map[string]any{
							"fetch_error":   errLabel,
							"redirect_loop": errors.Is(fetchErr, ErrRedirectLoop),
						})
						_, _ = s.store.UpsertCrawledPage(persistCtx, db.CrawledPageInput{
							CrawlRunID:        run.ID,
							SiteID:            site.ID,
							RequestedURL:      qItem.URL,
							URL:               qItem.URL,
							FinalURL:          out.FinalURL,
							Depth:             qItem.Depth,
							StatusCode:        0,
							RedirectHops:      uint8(minInt(out.RedirectHops, 255)), // #nosec G115 -- clamped 0..255
							RedirectChainJSON: marshalStrSlice(out.RedirectChain),
							InSitemap:         inMap(sitemapSet, qItem.URL),
							HeadersMetaJSON:   string(headersMeta),
						})
						continue
					}

					crawledCount.Add(1)
					_ = s.store.MarkCrawlQueueURL(persistCtx, qItem.ID, "done", "")

					isHTML := out.ContentType == "text/html" || out.ContentType == "application/xhtml+xml" || (out.ContentType == "" && len(out.Body) > 0)
					var analysis PageAnalysis
					if isHTML && out.StatusCode >= 200 && out.StatusCode < 400 && fetchErr == nil {
						analysis = AnalyzeHTML(out.FinalURL, out.Body, allowedMap)
					}

					isIndexable := out.StatusCode >= 200 && out.StatusCode < 300 &&
						!containsNoindex(analysis.MetaRobots) && !containsNoindex(out.XRobotsTag)
					_, rawHasQuery, _ := NormalizeURL(qItem.URL, true)

					headersMeta, _ := json.Marshal(map[string]any{
						"x_robots_tag":          out.XRobotsTag,
						"content_encoding":      out.ContentEncoding,
						"has_og_title":          analysis.HasOGTitle,
						"has_og_description":    analysis.HasOGDescription,
						"empty_headings":        analysis.EmptyHeadings,
						"heading_issues":        analysis.HeadingHierarchyIssues,
						"images_empty_alt":      analysis.ImagesEmptyAlt,
						"blocking_head_scripts": analysis.BlockingHeadScripts,
						"blocking_stylesheets":  analysis.BlockingStylesheets,
						"has_query_params":      rawHasQuery,
						"robots_found":          meta.RobotsFound,
						"robots_status_code":    meta.RobotsStatusCode,
					})

					pageID, upErr := s.store.UpsertCrawledPage(persistCtx, db.CrawledPageInput{
						CrawlRunID:              run.ID,
						SiteID:                  site.ID,
						RequestedURL:            qItem.URL,
						URL:                     qItem.URL,
						FinalURL:                out.FinalURL,
						Depth:                   qItem.Depth,
						StatusCode:              uint16(minInt(out.StatusCode, 65535)), // #nosec G115 -- bounded HTTP status
						RedirectHops:            uint8(minInt(out.RedirectHops, 255)),  // #nosec G115 -- clamped 0..255
						RedirectChainJSON:       marshalStrSlice(out.RedirectChain),
						ContentType:             out.ContentType,
						Title:                   analysis.Title,
						MetaDescription:         analysis.MetaDescription,
						CanonicalURL:            analysis.CanonicalURL,
						MetaRobots:              analysis.MetaRobots,
						H1Text:                  firstStr(analysis.H1Texts),
						H1Count:                 uint16(minInt(len(analysis.H1Texts), 65535)), // #nosec G115 -- bounded
						H2Count:                 uint16(minInt(len(analysis.H2Texts), 65535)), // #nosec G115 -- bounded
						H2TextsJSON:             marshalStrSlice(analysis.H2Texts),
						WordCount:               uint32(minInt(analysis.WordCount, 10_000_000)), // #nosec G115 -- bounded
						ResponseBytes:           uint32(minInt(out.ResponseBytes, 50_000_000)),  // #nosec G115 -- bounded
						TTFBMS:                  out.TTFBMS,
						InSitemap:               inMap(sitemapSet, qItem.URL) || inMap(sitemapSet, out.FinalURL),
						OutboundInternalLinks:   uint32(minInt(analysis.OutboundInternal, 10000)),  // #nosec G115 -- bounded
						OutboundExternalLinks:   uint32(minInt(analysis.OutboundExternal, 10000)),  // #nosec G115 -- bounded
						ImagesTotal:             uint32(minInt(len(analysis.Images), 10000)),       // #nosec G115 -- bounded
						ImagesMissingAlt:        uint32(minInt(analysis.ImagesMissingAlt, 10000)),  // #nosec G115 -- bounded
						ImagesMissingDimensions: uint32(minInt(analysis.ImagesMissingDims, 10000)), // #nosec G115 -- bounded
						HasViewport:             analysis.HasViewport,
						IsIndexable:             isIndexable,
						ContentHash:             analysis.ContentHash,
						HeadersMetaJSON:         string(headersMeta),
					})
					if upErr != nil {
						s.log.Warn("failed to persist crawled page", "url", qItem.URL, "error", upErr)
						continue
					}

					var linkInputs []db.CrawlLinkInput
					var nextURLs []db.CrawlQueueItemInput
					for _, l := range analysis.Links {
						linkInputs = append(linkInputs, db.CrawlLinkInput{
							TargetURL:  l.TargetURL,
							AnchorText: l.AnchorText,
							RelAttr:    l.Rel,
							IsInternal: l.IsInternal,
						})
						if l.IsInternal && qItem.Depth+1 <= run.MaxDepth {
							nextURLs = append(nextURLs, db.CrawlQueueItemInput{
								URL:        l.TargetURL,
								Depth:      qItem.Depth + 1,
								SourceType: "link",
							})
						}
					}

					var assetInputs []db.CrawlAssetInput
					for _, img := range analysis.Images {
						assetInputs = append(assetInputs, db.CrawlAssetInput{
							AssetURL:      img.URL,
							AssetType:     "image",
							AltText:       img.AltText,
							HasAlt:        img.HasAlt,
							WidthAttr:     img.WidthAttr,
							HeightAttr:    img.HeightAttr,
							HasDimensions: img.HasDimensions,
							FormatHint:    img.FormatHint,
						})
					}

					var sdInputs []db.StructuredDataInput
					for _, sd := range analysis.StructuredData {
						sdInputs = append(sdInputs, db.StructuredDataInput{
							SchemaType:           sd.SchemaType,
							IsValidJSON:          sd.IsValidJSON,
							ValidationErrorsJSON: marshalStrSlice(sd.ValidationErrors),
							PayloadJSON:          sd.RawJSON,
						})
					}

					_ = s.store.ReplacePageLinksAndAssets(persistCtx, run.ID, pageID, linkInputs, assetInputs, sdInputs)
					if len(nextURLs) > 0 && discoveredCnt.Load() < run.MaxPages*3 {
						_ = s.store.EnqueueCrawlURLs(persistCtx, run.ID, nextURLs)
						discoveredCnt.Add(uint32(len(nextURLs))) // #nosec G115 -- bounded batch
					}
				}
			}()
		}
		wg.Wait()

		_ = s.store.UpdateCrawlRunProgress(persistCtx, run.ID, "running",
			crawledCount.Load(), discoveredCnt.Load(), failedCount.Load(), uint32(len(sitemapURLs)), 0, "", nil, nil) // #nosec G115 -- bounded length
	}

	_ = s.store.UpdatePageInboundCounts(persistCtx, run.ID)

	meta.RobotsDisallowedCount = int(robotsDisCnt.Load())
	if cfgBytes, mErr := json.Marshal(meta); mErr == nil {
		_ = s.store.UpdateCrawlRunConfig(persistCtx, run.ID, string(cfgBytes))
	}
	finalStatus := "completed"
	errMsg := ""
	if cancelled {
		finalStatus = "cancelled"
		errMsg = "Crawl cancelled by request or shutdown"
	} else if pressureStops.Load() >= 3 {
		errMsg = "Crawl paused early due to host rate limiting (429/503)"
	}

	finTime := time.Now().UTC()
	_ = s.store.UpdateCrawlRunProgress(persistCtx, run.ID, finalStatus,
		crawledCount.Load(), discoveredCnt.Load(), failedCount.Load(), uint32(len(sitemapURLs)), 0, errMsg, nil, &finTime) // #nosec G115 -- bounded length

	if finalStatus == "completed" && s.onCompleted != nil {
		s.onCompleted(persistCtx, site.ID, run.ID)
	}
	return nil
}

func containsNoindex(directive string) bool {
	return strings.Contains(strings.ToLower(directive), "noindex")
}

func parseRetryAfter(raw string, def time.Duration) time.Duration {
	if raw == "" {
		return def
	}
	if secs, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil && secs > 0 {
		if secs > 20 {
			secs = 20
		}
		return time.Duration(secs) * time.Second
	}
	if ts, err := http.ParseTime(raw); err == nil {
		d := time.Until(ts)
		if d > 0 && d <= 20*time.Second {
			return d
		}
	}
	return def
}

func marshalStrSlice(items []string) string {
	if len(items) == 0 {
		return ""
	}
	b, _ := json.Marshal(items)
	return string(b)
}

func firstStr(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

func inMap(m map[string]struct{}, k string) bool {
	_, ok := m[k]
	return ok
}

func minInt(a, b int) int {
	if a < 0 {
		return 0
	}
	if a > b {
		return b
	}
	return a
}
