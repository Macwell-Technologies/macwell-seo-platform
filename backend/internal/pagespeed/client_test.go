package pagespeed

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakePSIStore struct {
	db.Store
	audits []db.PageSpeedAuditRecord
	quotas uint32
}

func (f *fakePSIStore) GetLatestCachedPageSpeedAudit(ctx context.Context, siteID uint64, pageURL, strategy string, maxAge time.Duration) (db.PageSpeedAuditRecord, error) {
	cutoff := time.Now().UTC().Add(-maxAge)
	for i := len(f.audits) - 1; i >= 0; i-- {
		a := f.audits[i]
		if a.SiteID == siteID && a.PageURL == pageURL && a.Strategy == strategy && a.Status == "completed" && a.AuditedAt.After(cutoff) {
			return a, nil
		}
	}
	return db.PageSpeedAuditRecord{}, db.ErrNotFound
}

func (f *fakePSIStore) SavePageSpeedAudit(ctx context.Context, rec db.PageSpeedAuditRecord) (db.PageSpeedAuditRecord, error) {
	rec.ID = uint64(len(f.audits) + 1)
	if rec.AuditedAt.IsZero() {
		rec.AuditedAt = time.Now().UTC()
	}
	f.audits = append(f.audits, rec)
	return rec, nil
}

func (f *fakePSIStore) IncrementAPIQuota(ctx context.Context, provider string, siteID uint64, quotaDate time.Time, reqDelta, tokenDelta uint32, rateLimited bool) error {
	f.quotas += reqDelta
	return nil
}

func (f *fakePSIStore) GetAPIQuotaUsage(ctx context.Context, provider string, siteID uint64, quotaDate time.Time) (db.APIQuotaRecord, error) {
	return db.APIQuotaRecord{Provider: provider, SiteID: siteID, RequestsCount: f.quotas}, nil
}

func TestPSIServiceRequiresKeyAndParsesLabVsFieldAndCaches(t *testing.T) {
	store := &fakePSIStore{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	site := db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}

	// 1. Missing key reports ErrNotConfigured honestly.
	unconf := NewService(config.Config{}, store, log)
	if _, err := unconf.RunAudit(context.Background(), site, "https://macwelltechnologies.com/", "mobile", false); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}

	// 2. Mock PSI v5 server tests retry on 429, key header isolation, no CrUX field data on desktop, and CrUX field data on mobile.
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "secret-psi-key" {
			t.Fatalf("expected API key in X-Goog-Api-Key header")
		}
		if r.URL.Query().Get("key") != "" {
			t.Fatalf("API key must NOT be leaked in query string")
		}
		n := calls.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		strategy := r.URL.Query().Get("strategy")
		payload := map[string]any{
			"lighthouseResult": map[string]any{
				"categories": map[string]any{
					"performance":    map[string]any{"score": 0.88},
					"accessibility":  map[string]any{"score": 0.94},
					"best-practices": map[string]any{"score": 0.92},
					"seo":            map[string]any{"score": 0.96},
				},
				"audits": map[string]any{
					"largest-contentful-paint": map[string]any{"id": "largest-contentful-paint", "numericValue": 2150.0, "score": 0.82},
					"cumulative-layout-shift":  map[string]any{"id": "cumulative-layout-shift", "numericValue": 0.04, "score": 0.99},
					"first-contentful-paint":   map[string]any{"id": "first-contentful-paint", "numericValue": 1100.0, "score": 0.95},
					"speed-index":              map[string]any{"id": "speed-index", "numericValue": 2400.0, "score": 0.88},
					"total-blocking-time":      map[string]any{"id": "total-blocking-time", "numericValue": 90.0, "score": 0.96},
					"server-response-time":     map[string]any{"id": "server-response-time", "numericValue": 180.0, "score": 0.95},
					"render-blocking-resources": map[string]any{
						"id": "render-blocking-resources", "title": "Eliminate render-blocking resources",
						"displayValue": "Potential savings of 220 ms", "score": 0.5,
						"details": map[string]any{"type": "opportunity", "overallSavingsMs": 220.0},
					},
				},
			},
		}
		if strategy == "mobile" {
			payload["loadingExperience"] = map[string]any{
				"overall_category": "AVERAGE",
				"metrics": map[string]any{
					"LARGEST_CONTENTFUL_PAINT_MS":   map[string]any{"percentile": 2400.0},
					"INTERACTION_TO_NEXT_PAINT":     map[string]any{"percentile": 165.0},
					"CUMULATIVE_LAYOUT_SHIFT_SCORE": map[string]any{"percentile": 8.0},
				},
			}
		}
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer srv.Close()

	svc := NewService(config.Config{GooglePSIAPIKey: "secret-psi-key"}, store, log).WithEndpoint(srv.URL)

	// Reject off-domain URLs.
	if _, err := svc.RunAudit(context.Background(), site, "https://evil.example/", "mobile", false); !errors.Is(err, ErrUnauthorizedURL) {
		t.Fatalf("expected ErrUnauthorizedURL, got %v", err)
	}

	// Mobile run (hits 429 once then succeeds, parses CrUX field + Lighthouse lab).
	mobRes, err := svc.RunAudit(context.Background(), site, "https://macwelltechnologies.com/", "mobile", false)
	if err != nil {
		t.Fatalf("mobile RunAudit failed: %v", err)
	}
	if mobRes.FromCache || !mobRes.Audit.FieldAvailable || mobRes.Audit.FieldCLS == nil || *mobRes.Audit.FieldCLS != 0.08 {
		t.Fatalf("expected uncached mobile audit with CrUX CLS=0.08, got %+v", mobRes)
	}
	if mobRes.Audit.PerformanceScore == nil || *mobRes.Audit.PerformanceScore != 88 || *mobRes.Audit.LabLCPMS != 2150 {
		t.Fatalf("expected Lighthouse lab metrics perf=88 lcp=2150, got %+v", mobRes.Audit)
	}

	// Subsequent mobile run within TTL returns cached result without calling HTTP server again.
	callsBefore := calls.Load()
	cachedRes, err := svc.RunAudit(context.Background(), site, "https://macwelltechnologies.com/", "mobile", false)
	if err != nil || !cachedRes.FromCache || calls.Load() != callsBefore {
		t.Fatalf("expected cache hit without HTTP call, got fromCache=%v calls=%d/%d err=%v", cachedRes.FromCache, calls.Load(), callsBefore, err)
	}

	// Desktop run with missing loadingExperience leaves FieldAvailable=false cleanly.
	deskRes, err := svc.RunAudit(context.Background(), site, "https://macwelltechnologies.com/", "desktop", true)
	if err != nil || deskRes.Audit.FieldAvailable || deskRes.Audit.FieldLCPMS != nil {
		t.Fatalf("expected desktop audit with FieldAvailable=false when CrUX missing, got %+v err=%v", deskRes, err)
	}
}
