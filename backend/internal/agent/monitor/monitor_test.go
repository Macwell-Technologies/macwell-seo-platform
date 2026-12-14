package monitor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

func TestSampleSystemMetricsAndLiveProbe(t *testing.T) {
	m := SampleSystemMetrics(2048, 32.0)
	if m.HeapAllocMB <= 0 || m.Goroutines == 0 {
		t.Fatalf("expected positive runtime memory & goroutine stats, got %+v", m)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>Macwell Technologies</title><meta name="description" content="Custom Software"><meta name="viewport" content="width=device-width, initial-scale=1"></head><body><h1>Software Engineering</h1></body></html>`))
	}))
	defer srv.Close()

	mon := New(nil).WithPolicyForTest(func() crawler.SecurityPolicy {
		return crawler.NewSitePolicy([]string{"127.0.0.1"}).EnableTestLoopbackTransport()
	})

	snap := mon.ProbeURL(context.Background(), db.SiteRecord{Domain: "127.0.0.1", BaseURL: srv.URL}, srv.URL)
	if !snap.Healthy || snap.StatusCode != 200 || snap.Title != "Macwell Technologies" || !snap.HasViewport || snap.H1Count != 1 {
		t.Fatalf("unexpected ProbeURL snapshot: %+v", snap)
	}
}
