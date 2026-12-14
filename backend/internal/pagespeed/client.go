package pagespeed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

const (
	DefaultEndpoint = "https://www.googleapis.com/pagespeedonline/v5/runPagespeed"
	ProviderName    = "google_pagespeed"
	DefaultCacheTTL = 6 * time.Hour
	DailySoftCap    = 2000
)

var (
	ErrNotConfigured   = errors.New("GOOGLE_PSI_API_KEY is not configured; PageSpeed Insights audits require one-time API key setup")
	ErrQuotaExceeded   = errors.New("daily PageSpeed Insights soft quota limit reached")
	ErrInvalidStrategy = errors.New("strategy must be mobile or desktop")
	ErrUnauthorizedURL = errors.New("audited URL must belong to the selected monitored site")
)

// Service executes bounded, cached Google PageSpeed Insights v5 audits.
type Service struct {
	cfg        config.Config
	store      db.Store
	log        *slog.Logger
	endpoint   string
	cacheTTL   time.Duration
	httpClient *http.Client
	sem        chan struct{}
}

// NewService constructs a PageSpeed Insights v5 client wrapper.
func NewService(cfg config.Config, store db.Store, log *slog.Logger) *Service {
	return &Service{
		cfg:      cfg,
		store:    store,
		log:      log,
		endpoint: DefaultEndpoint,
		cacheTTL: DefaultCacheTTL,
		httpClient: &http.Client{
			Timeout: 65 * time.Second, // Lighthouse on PSI v5 can take 15-45s
		},
		sem: make(chan struct{}, 1), // Serialize PSI requests conservatively on VPS
	}
}

// WithEndpoint overrides the PSI v5 API base URL in tests.
func (s *Service) WithEndpoint(raw string) *Service {
	s.endpoint = raw
	return s
}

// IsConfigured reports whether GOOGLE_PSI_API_KEY is available server-side.
func (s *Service) IsConfigured() bool {
	return strings.TrimSpace(s.cfg.GooglePSIAPIKey) != ""
}

// AuditItem summarizes one top opportunity or diagnostic returned by Lighthouse.
type AuditItem struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	Description  string  `json:"description,omitempty"`
	DisplayValue string  `json:"display_value,omitempty"`
	Score        float64 `json:"score"`
	SavingsMS    float64 `json:"savings_ms,omitempty"`
}

// AuditResult wraps the persisted PSI audit alongside whether it came from cache.
type AuditResult struct {
	Audit     db.PageSpeedAuditRecord `json:"audit"`
	FromCache bool                    `json:"from_cache"`
}

// RunAudit executes or returns a cached PSI v5 audit for strategy ("mobile" or "desktop").
func (s *Service) RunAudit(ctx context.Context, site db.SiteRecord, targetURL, strategy string, force bool) (AuditResult, error) {
	strategy = strings.ToLower(strings.TrimSpace(strategy))
	if strategy != "mobile" && strategy != "desktop" {
		return AuditResult{}, ErrInvalidStrategy
	}
	if !s.IsConfigured() {
		return AuditResult{}, ErrNotConfigured
	}

	parsedTarget, err := url.Parse(strings.TrimSpace(targetURL))
	if err != nil || (parsedTarget.Scheme != "http" && parsedTarget.Scheme != "https") {
		return AuditResult{}, ErrUnauthorizedURL
	}
	if !hostMatchesSite(parsedTarget.Hostname(), site) {
		return AuditResult{}, ErrUnauthorizedURL
	}
	cleanURL := parsedTarget.String()

	if !force {
		if cached, cErr := s.store.GetLatestCachedPageSpeedAudit(ctx, site.ID, cleanURL, strategy, s.cacheTTL); cErr == nil {
			return AuditResult{Audit: cached, FromCache: true}, nil
		}
	}

	today := time.Now().UTC()
	if q, qErr := s.store.GetAPIQuotaUsage(ctx, ProviderName, site.ID, today); qErr == nil && q.RequestsCount >= DailySoftCap {
		return AuditResult{}, ErrQuotaExceeded
	}

	// Acquire single-slot semaphore honoring context cancellation.
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		return AuditResult{}, ctx.Err()
	}

	rawResp, statusCode, fetchErr := s.callPSIV5WithRetry(ctx, cleanURL, strategy)
	_ = s.store.IncrementAPIQuota(ctx, ProviderName, site.ID, today, 1, 0, statusCode == http.StatusTooManyRequests)
	if fetchErr != nil {
		failedRec := db.PageSpeedAuditRecord{
			SiteID:       site.ID,
			PageURL:      cleanURL,
			Strategy:     strategy,
			Status:       "failed",
			DataSource:   "pagespeed_insights_v5",
			ErrorMessage: fetchErr.Error(),
		}
		_, _ = s.store.SavePageSpeedAudit(context.Background(), failedRec)
		return AuditResult{}, fetchErr
	}

	rec, parseErr := parsePSIResponse(site.ID, cleanURL, strategy, rawResp)
	if parseErr != nil {
		return AuditResult{}, parseErr
	}

	saved, saveErr := s.store.SavePageSpeedAudit(ctx, rec)
	if saveErr != nil {
		return AuditResult{}, saveErr
	}
	return AuditResult{Audit: saved, FromCache: false}, nil
}

func (s *Service) callPSIV5WithRetry(ctx context.Context, pageURL, strategy string) ([]byte, int, error) {
	u, err := url.Parse(s.endpoint)
	if err != nil {
		return nil, 0, fmt.Errorf("invalid PSI endpoint: %w", err)
	}
	q := u.Query()
	q.Set("url", pageURL)
	q.Set("strategy", strategy)
	for _, cat := range []string{"performance", "accessibility", "best-practices", "seo"} {
		q.Add("category", cat)
	}
	u.RawQuery = q.Encode()

	backoff := 1 * time.Second
	var lastStatus int
	var lastErr error

	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			t := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				t.Stop()
				return nil, lastStatus, ctx.Err()
			case <-t.C:
			}
			backoff *= 2
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, 0, err
		}
		// Pass key via HTTP header rather than query string so transport logs never contain GOOGLE_PSI_API_KEY.
		req.Header.Set("X-Goog-Api-Key", s.cfg.GooglePSIAPIKey)

		resp, err := s.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("PSI request failed: %w", err)
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
		_ = resp.Body.Close()
		lastStatus = resp.StatusCode
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("PSI transient HTTP %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, resp.StatusCode, fmt.Errorf("PSI returned HTTP %d", resp.StatusCode)
		}
		return body, resp.StatusCode, nil
	}
	if lastErr == nil {
		lastErr = errors.New("PSI request exhausted retries")
	}
	return nil, lastStatus, lastErr
}

type psiAPIResponse struct {
	LoadingExperience *struct {
		OverallCategory string `json:"overall_category"`
		Metrics         map[string]struct {
			Percentile float64 `json:"percentile"`
			Category   string  `json:"category"`
		} `json:"metrics"`
	} `json:"loadingExperience"`
	LighthouseResult *struct {
		Categories map[string]struct {
			Score *float64 `json:"score"`
		} `json:"categories"`
		Audits map[string]struct {
			ID           string   `json:"id"`
			Title        string   `json:"title"`
			Description  string   `json:"description"`
			Score        *float64 `json:"score"`
			DisplayValue string   `json:"displayValue"`
			NumericValue *float64 `json:"numericValue"`
			Details      *struct {
				Type             string   `json:"type"`
				OverallSavingsMS *float64 `json:"overallSavingsMs"`
			} `json:"details"`
		} `json:"audits"`
	} `json:"lighthouseResult"`
}

func parsePSIResponse(siteID uint64, pageURL, strategy string, raw []byte) (db.PageSpeedAuditRecord, error) {
	var apiResp psiAPIResponse
	if err := json.Unmarshal(raw, &apiResp); err != nil {
		return db.PageSpeedAuditRecord{}, fmt.Errorf("decode PSI v5 response: %w", err)
	}

	rec := db.PageSpeedAuditRecord{
		SiteID:     siteID,
		PageURL:    pageURL,
		Strategy:   strategy,
		Status:     "completed",
		DataSource: "pagespeed_insights_v5",
	}

	// CrUX Field Data (strictly populated only when Google returns actual field observations)
	if apiResp.LoadingExperience != nil && len(apiResp.LoadingExperience.Metrics) > 0 {
		rec.FieldAvailable = true
		rec.FieldCategory = apiResp.LoadingExperience.OverallCategory
		if m, ok := apiResp.LoadingExperience.Metrics["LARGEST_CONTENTFUL_PAINT_MS"]; ok {
			rec.FieldLCPMS = floatToUint32Ptr(m.Percentile)
		}
		if m, ok := apiResp.LoadingExperience.Metrics["INTERACTION_TO_NEXT_PAINT"]; ok {
			rec.FieldINPMS = floatToUint32Ptr(m.Percentile)
		}
		if m, ok := apiResp.LoadingExperience.Metrics["CUMULATIVE_LAYOUT_SHIFT_SCORE"]; ok {
			// CrUX v5 encodes CLS percentile scaled by 100 (e.g., 12 -> 0.12).
			v := math.Round(m.Percentile) / 100.0
			rec.FieldCLS = &v
		}
		if m, ok := apiResp.LoadingExperience.Metrics["FIRST_CONTENTFUL_PAINT_MS"]; ok {
			rec.FieldFCPMS = floatToUint32Ptr(m.Percentile)
		}
		if m, ok := apiResp.LoadingExperience.Metrics["EXPERIMENTAL_TIME_TO_FIRST_BYTE"]; ok {
			rec.FieldTTFBMS = floatToUint32Ptr(m.Percentile)
		}
	}

	// Lighthouse Lab Data (explicitly stored in Lab* columns)
	var opportunities []AuditItem
	var diagnostics []AuditItem
	if apiResp.LighthouseResult != nil {
		cats := apiResp.LighthouseResult.Categories
		rec.PerformanceScore = scaleCategoryScore(cats["performance"].Score)
		rec.AccessibilityScore = scaleCategoryScore(cats["accessibility"].Score)
		rec.BestPracticesScore = scaleCategoryScore(cats["best-practices"].Score)
		rec.SEOScore = scaleCategoryScore(cats["seo"].Score)

		audits := apiResp.LighthouseResult.Audits
		if a, ok := audits["largest-contentful-paint"]; ok && a.NumericValue != nil {
			rec.LabLCPMS = floatToUint32Ptr(*a.NumericValue)
		}
		if a, ok := audits["cumulative-layout-shift"]; ok && a.NumericValue != nil {
			v := math.Round(*a.NumericValue*1000) / 1000
			rec.LabCLS = &v
		}
		if a, ok := audits["first-contentful-paint"]; ok && a.NumericValue != nil {
			rec.LabFCPMS = floatToUint32Ptr(*a.NumericValue)
		}
		if a, ok := audits["speed-index"]; ok && a.NumericValue != nil {
			rec.LabSpeedIndexMS = floatToUint32Ptr(*a.NumericValue)
		}
		if a, ok := audits["total-blocking-time"]; ok && a.NumericValue != nil {
			rec.LabTBTMS = floatToUint32Ptr(*a.NumericValue)
		}
		if a, ok := audits["server-response-time"]; ok && a.NumericValue != nil {
			rec.LabTTFBMS = floatToUint32Ptr(*a.NumericValue)
		}

		for id, a := range audits {
			if a.Score == nil || *a.Score >= 0.9 || a.Details == nil {
				continue
			}
			item := AuditItem{
				ID:           id,
				Title:        a.Title,
				DisplayValue: a.DisplayValue,
				Score:        math.Round(*a.Score*100) / 100,
			}
			if a.Details.Type == "opportunity" {
				if a.Details.OverallSavingsMS != nil {
					item.SavingsMS = math.Round(*a.Details.OverallSavingsMS)
				}
				opportunities = append(opportunities, item)
			} else if a.Details.Type == "table" || a.Details.Type == "list" {
				diagnostics = append(diagnostics, item)
			}
		}
		sort.Slice(opportunities, func(i, j int) bool { return opportunities[i].SavingsMS > opportunities[j].SavingsMS })
		if len(opportunities) > 10 {
			opportunities = opportunities[:10]
		}
		sort.Slice(diagnostics, func(i, j int) bool { return diagnostics[i].Score < diagnostics[j].Score })
		if len(diagnostics) > 10 {
			diagnostics = diagnostics[:10]
		}
	}

	if len(opportunities) > 0 {
		b, _ := json.Marshal(opportunities)
		rec.OpportunitiesJSON = string(b)
	}
	if len(diagnostics) > 0 {
		b, _ := json.Marshal(diagnostics)
		rec.DiagnosticsJSON = string(b)
	}
	return rec, nil
}

func scaleCategoryScore(s *float64) *uint16 {
	if s == nil || *s < 0 {
		return nil
	}
	v := uint16(math.Min(100, math.Round(*s*100)))
	return &v
}

func floatToUint32Ptr(v float64) *uint32 {
	if v < 0 {
		return nil
	}
	r := math.Round(v)
	if r > 4_000_000_000 {
		r = 4_000_000_000
	}
	u := uint32(r)
	return &u
}

func hostMatchesSite(host string, site db.SiteRecord) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	siteDom := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(site.Domain), "."))
	if h == siteDom || h == "www."+siteDom || "www."+h == siteDom {
		return true
	}
	if u, err := url.Parse(site.BaseURL); err == nil {
		bh := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		if h == bh {
			return true
		}
	}
	return false
}
