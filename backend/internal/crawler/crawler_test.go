package crawler

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// --- Fake in-memory crawl store ---

type fakeCrawlStore struct {
	db.Store
	mu     sync.Mutex
	runs   map[uint64]db.CrawlRunRecord
	nextID uint64
	queue  map[uint64][]queueEntry
	pages  map[uint64]map[string]db.CrawledPageRecord
	pageID uint64
	links  map[uint64][]db.CrawlLinkRecord
	assets map[uint64][]db.CrawlAssetRecord
	sd     map[uint64][]db.StructuredDataRecord
}

type queueEntry struct {
	rec    db.CrawlQueueRecord
	status string
	hash   string
	errMsg string
}

func newFakeCrawlStore() *fakeCrawlStore {
	return &fakeCrawlStore{
		runs:   map[uint64]db.CrawlRunRecord{},
		queue:  map[uint64][]queueEntry{},
		pages:  map[uint64]map[string]db.CrawledPageRecord{},
		links:  map[uint64][]db.CrawlLinkRecord{},
		assets: map[uint64][]db.CrawlAssetRecord{},
		sd:     map[uint64][]db.StructuredDataRecord{},
	}
}

func (f *fakeCrawlStore) CreateCrawlRun(ctx context.Context, in db.CrawlRunInput) (db.CrawlRunRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	rec := db.CrawlRunRecord{
		ID:            f.nextID,
		SiteID:        in.SiteID,
		TriggerType:   in.TriggerType,
		Status:        "queued",
		RobotsChecked: in.RobotsChecked,
		MaxPages:      in.MaxPages,
		MaxDepth:      in.MaxDepth,
		DelayMS:       in.DelayMS,
		Concurrency:   in.Concurrency,
		ConfigJSON:    in.ConfigJSON,
		CreatedAt:     time.Now().UTC(),
	}
	f.runs[rec.ID] = rec
	return rec, nil
}

func (f *fakeCrawlStore) GetCrawlRun(ctx context.Context, runID uint64) (db.CrawlRunRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.runs[runID]
	if !ok {
		return db.CrawlRunRecord{}, db.ErrNotFound
	}
	return r, nil
}

func (f *fakeCrawlStore) UpdateCrawlRunProgress(ctx context.Context, runID uint64, status string, pagesCrawled, urlsDiscovered, pagesFailed, sitemapURLs, issuesFound uint32, errMsg string, startedAt, finishedAt *time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.runs[runID]
	r.Status = status
	r.PagesCrawled = pagesCrawled
	r.URLsDiscovered = urlsDiscovered
	r.PagesFailed = pagesFailed
	r.SitemapURLsFound = sitemapURLs
	r.IssuesFound = issuesFound
	r.ErrorMessage = errMsg
	if startedAt != nil {
		r.StartedAt = startedAt
	}
	if finishedAt != nil {
		r.FinishedAt = finishedAt
	}
	f.runs[runID] = r
	return nil
}

func (f *fakeCrawlStore) UpdateCrawlRunConfig(ctx context.Context, runID uint64, configJSON string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.runs[runID]
	r.ConfigJSON = configJSON
	f.runs[runID] = r
	return nil
}

func (f *fakeCrawlStore) RequestCancelCrawlRun(ctx context.Context, runID uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.runs[runID]
	r.CancelRequested = true
	f.runs[runID] = r
	return nil
}

func (f *fakeCrawlStore) IsCrawlCancelRequested(ctx context.Context, runID uint64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs[runID].CancelRequested, nil
}

func (f *fakeCrawlStore) EnqueueCrawlURLs(ctx context.Context, crawlRunID uint64, items []db.CrawlQueueItemInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.queue[crawlRunID]
	existing := map[string]bool{}
	for _, e := range list {
		existing[e.hash] = true
	}
	for _, it := range items {
		h := crypto.HashTokenSHA256(it.URL)
		if existing[h] {
			continue
		}
		existing[h] = true
		id := uint64(len(list) + 1)
		list = append(list, queueEntry{
			rec:    db.CrawlQueueRecord{ID: id, CrawlRunID: crawlRunID, URL: it.URL, Depth: it.Depth, SourceType: it.SourceType},
			status: "pending",
			hash:   h,
		})
	}
	f.queue[crawlRunID] = list
	return nil
}

func (f *fakeCrawlStore) ClaimNextCrawlURLs(ctx context.Context, crawlRunID uint64, limit int) ([]db.CrawlQueueRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := f.queue[crawlRunID]
	var claimed []db.CrawlQueueRecord
	for i := range list {
		if list[i].status == "pending" {
			list[i].status = "processing"
			claimed = append(claimed, list[i].rec)
			if len(claimed) >= limit {
				break
			}
		}
	}
	f.queue[crawlRunID] = list
	return claimed, nil
}

func (f *fakeCrawlStore) MarkCrawlQueueURL(ctx context.Context, id uint64, status, errMsg string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for runID, list := range f.queue {
		for i := range list {
			if list[i].rec.ID == id {
				list[i].status = status
				list[i].errMsg = errMsg
				f.queue[runID] = list
				return nil
			}
		}
	}
	return nil
}

func (f *fakeCrawlStore) UpsertCrawledPage(ctx context.Context, in db.CrawledPageInput) (uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pages[in.CrawlRunID] == nil {
		f.pages[in.CrawlRunID] = map[string]db.CrawledPageRecord{}
	}
	h := crypto.HashTokenSHA256(in.URL)
	existing, ok := f.pages[in.CrawlRunID][h]
	id := existing.ID
	if !ok {
		f.pageID++
		id = f.pageID
	}
	f.pages[in.CrawlRunID][h] = db.CrawledPageRecord{
		ID:                      id,
		CrawlRunID:              in.CrawlRunID,
		SiteID:                  in.SiteID,
		RequestedURL:            in.RequestedURL,
		URL:                     in.URL,
		FinalURL:                in.FinalURL,
		Depth:                   in.Depth,
		StatusCode:              in.StatusCode,
		RedirectHops:            in.RedirectHops,
		RedirectChainJSON:       in.RedirectChainJSON,
		ContentType:             in.ContentType,
		Title:                   in.Title,
		MetaDescription:         in.MetaDescription,
		CanonicalURL:            in.CanonicalURL,
		MetaRobots:              in.MetaRobots,
		H1Text:                  in.H1Text,
		H1Count:                 in.H1Count,
		H2Count:                 in.H2Count,
		H2TextsJSON:             in.H2TextsJSON,
		WordCount:               in.WordCount,
		ResponseBytes:           in.ResponseBytes,
		TTFBMS:                  in.TTFBMS,
		InSitemap:               in.InSitemap,
		OutboundInternalLinks:   in.OutboundInternalLinks,
		OutboundExternalLinks:   in.OutboundExternalLinks,
		ImagesTotal:             in.ImagesTotal,
		ImagesMissingAlt:        in.ImagesMissingAlt,
		ImagesMissingDimensions: in.ImagesMissingDimensions,
		HasViewport:             in.HasViewport,
		IsIndexable:             in.IsIndexable,
		ContentHash:             in.ContentHash,
		HeadersMetaJSON:         in.HeadersMetaJSON,
	}
	return id, nil
}

func (f *fakeCrawlStore) ReplacePageLinksAndAssets(ctx context.Context, crawlRunID, pageID uint64, links []db.CrawlLinkInput, assets []db.CrawlAssetInput, sd []db.StructuredDataInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	var pageURL string
	for _, p := range f.pages[crawlRunID] {
		if p.ID == pageID {
			pageURL = p.URL
			break
		}
	}
	for _, l := range links {
		f.links[crawlRunID] = append(f.links[crawlRunID], db.CrawlLinkRecord{
			CrawlRunID:   crawlRunID,
			SourcePageID: pageID,
			SourceURL:    pageURL,
			TargetURL:    l.TargetURL,
			TargetHash:   crypto.HashTokenSHA256(l.TargetURL),
			AnchorText:   l.AnchorText,
			RelAttr:      l.RelAttr,
			IsInternal:   l.IsInternal,
		})
	}
	for _, a := range assets {
		f.assets[crawlRunID] = append(f.assets[crawlRunID], db.CrawlAssetRecord{
			CrawlRunID:    crawlRunID,
			CrawledPageID: pageID,
			PageURL:       pageURL,
			AssetURL:      a.AssetURL,
			AssetType:     a.AssetType,
			AltText:       a.AltText,
			HasAlt:        a.HasAlt,
			WidthAttr:     a.WidthAttr,
			HeightAttr:    a.HeightAttr,
			HasDimensions: a.HasDimensions,
			FormatHint:    a.FormatHint,
		})
	}
	for _, s := range sd {
		f.sd[crawlRunID] = append(f.sd[crawlRunID], db.StructuredDataRecord{
			CrawledPageID:        pageID,
			PageURL:              pageURL,
			SchemaType:           s.SchemaType,
			IsValidJSON:          s.IsValidJSON,
			ValidationErrorsJSON: s.ValidationErrorsJSON,
			PayloadJSON:          s.PayloadJSON,
		})
	}
	return nil
}

func (f *fakeCrawlStore) UpdatePageInboundCounts(ctx context.Context, crawlRunID uint64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	inbound := map[string]map[uint64]bool{}
	for _, l := range f.links[crawlRunID] {
		if l.IsInternal {
			if inbound[l.TargetHash] == nil {
				inbound[l.TargetHash] = map[uint64]bool{}
			}
			inbound[l.TargetHash][l.SourcePageID] = true
		}
	}
	for h, p := range f.pages[crawlRunID] {
		p.InboundInternalLinks = uint32(len(inbound[h]))
		f.pages[crawlRunID][h] = p
	}
	return nil
}

// --- Static & rebinding DNS mocks ---

type staticResolver struct {
	mu      sync.Mutex
	records map[string][]netip.Addr
	calls   map[string]int
	rebind  map[string][][]netip.Addr
	err     error
}

func (r *staticResolver) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return nil, r.err
	}
	if r.calls == nil {
		r.calls = map[string]int{}
	}
	if seq, ok := r.rebind[host]; ok {
		idx := r.calls[host]
		r.calls[host]++
		if idx < len(seq) {
			return seq[idx], nil
		}
		return seq[len(seq)-1], nil
	}
	ips, ok := r.records[host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: host}
	}
	return ips, nil
}

func TestSSRFProtectionBlocksInternalAndMetadataDestinations(t *testing.T) {
	resolver := &staticResolver{
		records: map[string][]netip.Addr{
			"macwelltechnologies.com":            {netip.MustParseAddr("93.184.216.34")},
			"private.macwelltechnologies.com":    {netip.MustParseAddr("10.0.0.8")},
			"ipv6priv.macwelltechnologies.com":   {netip.MustParseAddr("fc00::1")},
			"ipv6link.macwelltechnologies.com":   {netip.MustParseAddr("fe80::1")},
			"ipv4mapped.macwelltechnologies.com": {netip.MustParseAddr("::ffff:127.0.0.1")},
			"nat64.macwelltechnologies.com":      {netip.MustParseAddr("64:ff9b::10.0.0.5")},
			"6to4.macwelltechnologies.com":       {netip.MustParseAddr("2002:7f00:0001::1")},
		},
	}

	policy := NewSitePolicy([]string{"macwelltechnologies.com"})
	policy.Resolver = resolver

	blockedCases := []string{
		"http://127.0.0.1/",
		"http://localhost/admin",
		"http://localhost:8080/api",
		"https://[::1]/",
		"http://169.254.169.254/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://10.0.0.1/",
		"http://172.18.0.1:3306/",
		"http://192.168.1.10/",
		"http://100.64.0.5/",
		"https://macwelltechnologies.com:8443/secret",
		"file:///etc/passwd",
		"ftp://macwelltechnologies.com/",
		"https://user:pass@macwelltechnologies.com/",
		"https://evil.example.com/",
		"https://private.macwelltechnologies.com/",
		"https://ipv6priv.macwelltechnologies.com/",
		"https://ipv6link.macwelltechnologies.com/",
		"https://ipv4mapped.macwelltechnologies.com/",
		"https://nat64.macwelltechnologies.com/",
		"https://6to4.macwelltechnologies.com/",
	}

	for _, raw := range blockedCases {
		if _, _, _, err := policy.ValidateURLAndResolve(context.Background(), raw); !errors.Is(err, ErrBlockedURL) {
			t.Fatalf("expected ErrBlockedURL for %q, got %v", raw, err)
		}
	}

	if _, _, ips, err := policy.ValidateURLAndResolve(context.Background(), "https://macwelltechnologies.com/services"); err != nil || len(ips) != 1 {
		t.Fatalf("expected authorized public host to validate, got ips=%v err=%v", ips, err)
	}
}

func TestSSRFBlockingPublicHostAndDNSFailure(t *testing.T) {
	resolver := &staticResolver{err: errors.New("dns timeout")}
	policy := NewSitePolicy([]string{"macwelltechnologies.com"})
	policy.Resolver = resolver
	if _, _, _, err := policy.ValidateURLAndResolve(context.Background(), "https://macwelltechnologies.com/"); !errors.Is(err, ErrBlockedURL) {
		t.Fatalf("expected ErrBlockedURL on DNS failure, got %v", err)
	}
}

func TestSSRFBlocksDNSRebindingAndRedirectsToPrivateOrUnauthorizedTargets(t *testing.T) {
	// Test DNS rebinding: 1st call (URL pre-check) returns public IP, 2nd call (inside DialContext) returns loopback.
	rebindResolver := &staticResolver{
		rebind: map[string][][]netip.Addr{
			"macwelltechnologies.com": {
				{netip.MustParseAddr("93.184.216.34")},
				{netip.MustParseAddr("127.0.0.1")},
			},
		},
	}
	policy := NewSitePolicy([]string{"macwelltechnologies.com"})
	policy.Resolver = rebindResolver
	fetcher := NewSafeFetcher(policy, DefaultUserAgent)

	if _, err := fetcher.Fetch(context.Background(), "https://macwelltechnologies.com/"); !errors.Is(err, ErrBlockedURL) {
		t.Fatalf("expected DNS rebinding attack to fail with ErrBlockedURL, got %v", err)
	}

	// Test redirect-to-private-IP & redirect-to-unauthorized-domain.
	privServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/to-private":
			http.Redirect(w, r, "http://10.10.0.5/internal", http.StatusFound)
		case "/to-external":
			http.Redirect(w, r, "https://other-domain.example/phish", http.StatusFound)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer privServer.Close()

	testPolicy := NewSitePolicy([]string{"127.0.0.1"}).EnableTestLoopbackTransport()
	testFetcher := NewSafeFetcher(testPolicy, DefaultUserAgent)

	if _, err := testFetcher.Fetch(context.Background(), privServer.URL+"/to-private"); !errors.Is(err, ErrBlockedURL) {
		t.Fatalf("expected redirect to private IP to fail with ErrBlockedURL, got %v", err)
	}
	if _, err := testFetcher.Fetch(context.Background(), privServer.URL+"/to-external"); !errors.Is(err, ErrBlockedURL) {
		t.Fatalf("expected redirect to unauthorized domain to fail with ErrBlockedURL, got %v", err)
	}
}

func TestSafeFetcherGuardsRedirectsLoopsSizeTypeGzipAndTimeout(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/loop-a", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop-b", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/loop-b", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop-a", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/huge", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(strings.Repeat("A", 2048)))
	})
	mux.HandleFunc("/binary", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write([]byte("ELF"))
	})
	mux.HandleFunc("/gzip-bomb", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Encoding", "gzip")
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		_, _ = gz.Write([]byte(strings.Repeat("B", 4096)))
		_ = gz.Close()
		_, _ = w.Write(buf.Bytes())
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(350 * time.Millisecond)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><body>slow</body></html>"))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	policy := NewSitePolicy([]string{"127.0.0.1"}).EnableTestLoopbackTransport()
	policy.MaxResponseBytes = 512
	policy.RequestTimeout = 150 * time.Millisecond
	fetcher := NewSafeFetcher(policy, DefaultUserAgent)

	if _, err := fetcher.Fetch(context.Background(), srv.URL+"/loop-a", "text/html"); !errors.Is(err, ErrRedirectLoop) {
		t.Fatalf("expected ErrRedirectLoop, got %v", err)
	}
	if _, err := fetcher.Fetch(context.Background(), srv.URL+"/huge", "text/html"); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected ErrResponseTooLarge, got %v", err)
	}
	if _, err := fetcher.Fetch(context.Background(), srv.URL+"/binary", "text/html"); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("expected ErrUnsupportedType, got %v", err)
	}
	if _, err := fetcher.Fetch(context.Background(), srv.URL+"/gzip-bomb", "text/html"); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("expected gzip expansion bomb to hit ErrResponseTooLarge, got %v", err)
	}
	if _, err := fetcher.Fetch(context.Background(), srv.URL+"/slow", "text/html"); err == nil {
		t.Fatal("expected request timeout on /slow")
	}
}

func TestCrawlerEndToEndRobotsSitemapDuplicatesBrokenAndRateLimit(t *testing.T) {
	var hits atomic.Int32
	var srvURL string

	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /private-area\nSitemap: " + srvURL + "/sitemap.xml\n"))
	})
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>` + srvURL + `/</loc></url>
  <url><loc>` + srvURL + `/services/crm-development</loc></url>
  <url><loc>` + srvURL + `/private-area</loc></url>
</urlset>`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
			<title>Macwell Technologies Home</title>
			<meta name="description" content="Custom software, CRM, SaaS and AI automation company.">
			<meta name="viewport" content="width=device-width, initial-scale=1">
			<link rel="canonical" href="` + srvURL + `/">
			<script type="application/ld+json">{"@context":"https://schema.org","@type":"Organization","name":"Macwell Technologies","url":"https://macwelltechnologies.com"}</script>
		</head><body>
			<h1>Custom Software Development</h1>
			<a href="/services/crm-development?utm_source=nav">CRM Development</a>
			<a href="/services/crm-development/">CRM Duplicate Slash</a>
			<a href="/broken-page">Broken Link</a>
			<a href="/rate-limited">Transient 429</a>
			<a href="/private-area">Disallowed</a>
			<a href="https://external.example.org/docs" rel="noopener">External Docs</a>
			<img src="/hero.webp" alt="Engineering team" width="1200" height="600">
		</body></html>`))
	})
	mux.HandleFunc("/services/crm-development", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
			<title>CRM Development | Macwell Technologies</title>
			<meta name="viewport" content="width=device-width, initial-scale=1">
		</head><body><h1>CRM Development</h1><p>Tailored CRM engineering.</p></body></html>`))
	})
	mux.HandleFunc("/broken-page", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	var rlHits atomic.Int32
	mux.HandleFunc("/rate-limited", func(w http.ResponseWriter, r *http.Request) {
		if rlHits.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>Recovered Page</title></head><body><h1>OK</h1></body></html>`))
	})
	mux.HandleFunc("/private-area", func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("crawler must not fetch /private-area disallowed by robots.txt")
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	store := newFakeCrawlStore()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := NewService(store, log).WithPolicyOverrideForTest(func(hosts []string) SecurityPolicy {
		p := NewSitePolicy(hosts).EnableTestLoopbackTransport()
		p.RequestTimeout = 3 * time.Second
		return p
	})

	site := db.SiteRecord{
		ID:               1,
		Domain:           "127.0.0.1",
		BaseURL:          srv.URL,
		MaxCrawlPages:    25,
		CrawlDelayMS:     10,
		RespectRobotsTxt: true,
	}
	run, err := svc.ExecuteCrawlSync(context.Background(), site, CrawlOptions{
		MaxPages:    25,
		MaxDepth:    3,
		DelayMS:     10,
		Concurrency: 1,
	})
	if err != nil {
		t.Fatalf("ExecuteCrawlSync failed: %v", err)
	}
	if run.Status != "completed" {
		t.Fatalf("expected completed run, got status=%s err=%s", run.Status, run.ErrorMessage)
	}

	pages := store.pages[run.ID]
	if len(pages) < 4 {
		t.Fatalf("expected /, /services/crm-development, /broken-page, /rate-limited crawled, got %d pages", len(pages))
	}

	crmCount := 0
	for _, p := range pages {
		if strings.HasSuffix(p.URL, "/services/crm-development") {
			crmCount++
			if !p.InSitemap || p.InboundInternalLinks == 0 {
				t.Fatalf("expected CRM page in_sitemap=true and inbound>0, got %+v", p)
			}
		}
		if strings.HasSuffix(p.URL, "/broken-page") && p.StatusCode != 404 {
			t.Fatalf("expected /broken-page 404, got %d", p.StatusCode)
		}
		if strings.HasSuffix(p.URL, "/private-area") {
			t.Fatal("disallowed URL must not appear in crawled_pages")
		}
	}
	if crmCount != 1 {
		t.Fatalf("expected duplicate URLs to normalize & deduplicate to 1 row, got %d", crmCount)
	}
	if len(store.sd[run.ID]) != 1 || store.sd[run.ID][0].SchemaType != "Organization" || !store.sd[run.ID][0].IsValidJSON {
		t.Fatalf("expected valid Organization JSON-LD item, got %+v", store.sd[run.ID])
	}
}

func TestCrawlerRespectsContextCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(120 * time.Millisecond)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head><title>Slow</title></head><body><a href="/p2">p2</a></body></html>`))
	}))
	defer srv.Close()

	store := newFakeCrawlStore()
	svc := NewService(store, slog.New(slog.NewTextHandler(io.Discard, nil))).WithPolicyOverrideForTest(func(hosts []string) SecurityPolicy {
		return NewSitePolicy(hosts).EnableTestLoopbackTransport()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()

	run, err := svc.ExecuteCrawlSync(ctx, db.SiteRecord{
		ID:               1,
		Domain:           "127.0.0.1",
		BaseURL:          srv.URL,
		MaxCrawlPages:    10,
		CrawlDelayMS:     1,
		RespectRobotsTxt: true,
	}, CrawlOptions{Concurrency: 1, DelayMS: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if run.Status != "cancelled" {
		t.Fatalf("expected cancelled crawl status, got %s", run.Status)
	}
}
