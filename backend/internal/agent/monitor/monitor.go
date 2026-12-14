package monitor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// SystemMetrics captures Go runtime memory and host CPU load telemetry cleanly without external commands.
type SystemMetrics struct {
	HeapAllocMB    float64 `json:"heap_alloc_mb"`
	SysMemMB       float64 `json:"sys_mem_mb"`
	Goroutines     uint32  `json:"goroutines"`
	CPULoad1M      float64 `json:"cpu_load_1m"`
	MemoryPressure bool    `json:"memory_pressure"`
	CPUPressure    bool    `json:"cpu_pressure"`
	AnyPressure    bool    `json:"any_pressure"`
}

// LivePageSnapshot records observed HTTP & passive HTML checks from a safe fetch.
type LivePageSnapshot struct {
	URL          string `json:"url"`
	StatusCode   int    `json:"status_code"`
	TTFBMS       uint32 `json:"ttfb_ms"`
	Title        string `json:"title,omitempty"`
	MetaDesc     string `json:"meta_description,omitempty"`
	CanonicalURL string `json:"canonical_url,omitempty"`
	H1Count      int    `json:"h1_count"`
	HasViewport  bool   `json:"has_viewport"`
	Healthy      bool   `json:"healthy"`
	CheckError   string `json:"check_error,omitempty"`
	CheckedAtUTC string `json:"checked_at_utc"`
}

// Monitor performs SSRF-safe live availability checks, lightweight technical probes,
// post-deployment verification, and continuous learning outcome evaluation.
type Monitor struct {
	store          db.Store
	policyOverride func() crawler.SecurityPolicy
}

// New constructs a Monitor backed by db.Store.
func New(store db.Store) *Monitor {
	return &Monitor{store: store}
}

// WithPolicyForTest overrides the SSRF policy strictly inside automated unit tests.
func (m *Monitor) WithPolicyForTest(fn func() crawler.SecurityPolicy) *Monitor {
	m.policyOverride = fn
	return m
}

// SampleSystemMetrics inspects Go memory stats and Linux 1m load average.
func SampleSystemMetrics(memSoftLimitMB uint32, cpuThreshold float64) SystemMetrics {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	heapMB := float64(ms.HeapAlloc) / (1024 * 1024)
	sysMB := float64(ms.Sys) / (1024 * 1024)
	g := runtime.NumGoroutine()
	if g < 0 {
		g = 0
	}
	load1m := readLinuxLoadAvg1M()
	memPressure := memSoftLimitMB > 0 && sysMB >= float64(memSoftLimitMB)
	cpuPressure := cpuThreshold > 0 && load1m >= cpuThreshold

	return SystemMetrics{
		HeapAllocMB:    float64(int(heapMB*100)) / 100,
		SysMemMB:       float64(int(sysMB*100)) / 100,
		Goroutines:     uint32(g), // #nosec G115 -- guarded non-negative
		CPULoad1M:      load1m,
		MemoryPressure: memPressure,
		CPUPressure:    cpuPressure,
		AnyPressure:    memPressure || cpuPressure,
	}
}

func readLinuxLoadAvg1M() float64 {
	f, err := os.Open("/proc/loadavg")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) == 0 {
		return 0
	}
	val, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || val < 0 {
		return 0
	}
	return val
}

// ProbeURL performs an SSRF-protected live HTTP + HTML metadata check for site.
func (m *Monitor) ProbeURL(ctx context.Context, site db.SiteRecord, targetURL string) LivePageSnapshot {
	if strings.TrimSpace(targetURL) == "" {
		targetURL = site.BaseURL
	}
	pol := crawler.NewSitePolicy([]string{site.Domain, "www." + strings.TrimPrefix(strings.ToLower(site.Domain), "www.")})
	if m.policyOverride != nil {
		pol = m.policyOverride()
	}
	pol.RequestTimeout = 15 * time.Second
	fetcher := crawler.NewSafeFetcher(pol, crawler.DefaultUserAgent)

	out, err := fetcher.Fetch(ctx, targetURL, "text/html", "application/xhtml+xml", "text/plain")
	snap := LivePageSnapshot{
		URL:          targetURL,
		StatusCode:   out.StatusCode,
		TTFBMS:       out.TTFBMS,
		CheckedAtUTC: time.Now().UTC().Format(time.RFC3339),
	}
	if err != nil {
		snap.CheckError = err.Error()
		return snap
	}
	if out.StatusCode < 200 || out.StatusCode >= 400 {
		snap.CheckError = fmt.Sprintf("unhealthy HTTP status %d", out.StatusCode)
		return snap
	}
	if len(out.Body) > 0 && (strings.Contains(out.ContentType, "html") || out.ContentType == "") {
		allowed := map[string]struct{}{strings.ToLower(site.Domain): {}}
		parsed := crawler.AnalyzeHTML(out.FinalURL, out.Body, allowed)
		snap.Title = parsed.Title
		snap.MetaDesc = parsed.MetaDescription
		snap.CanonicalURL = parsed.CanonicalURL
		snap.H1Count = len(parsed.H1Texts)
		snap.HasViewport = parsed.HasViewport
	}
	snap.Healthy = out.StatusCode >= 200 && out.StatusCode < 400
	return snap
}

// EvaluatePendingImpacts reviews continuous-learning impact records once observation data is available,
// comparing technical measurements and Search Console trends without claiming unfounded causation.
func (m *Monitor) EvaluatePendingImpacts(ctx context.Context, site db.SiteRecord) (int, error) {
	impacts, err := m.store.ListChangeImpacts(ctx, site.ID, 30)
	if err != nil {
		return 0, err
	}
	evaluated := 0
	for _, imp := range impacts {
		if imp.Outcome != "pending_observation" {
			continue
		}
		target := imp.TargetURL
		if target == "" {
			target = site.BaseURL
		}
		snap := m.ProbeURL(ctx, site, target)
		obsBytes, _ := json.Marshal(snap)

		now := time.Now().UTC()
		beforeReport, errBefore := m.store.QueryGSCAnalytics(ctx, site.ID, imp.CreatedAt.Add(-7*24*time.Hour), imp.CreatedAt, 20)
		afterReport, errAfter := m.store.QueryGSCAnalytics(ctx, site.ID, imp.CreatedAt, now, 20)
		gscBeforeJSON, _ := json.Marshal(beforeReport.Totals)
		gscAfterJSON, _ := json.Marshal(afterReport.Totals)

		outcome := "neutral"
		regressed := false
		notes := fmt.Sprintf("Observed HTTP=%d, TTFB=%dms on %s", snap.StatusCode, snap.TTFBMS, target)
		if !snap.Healthy || snap.StatusCode >= 400 {
			outcome = "regressed"
			regressed = true
			notes = fmt.Sprintf("Regression detected on %s: %s", target, snap.CheckError)
		} else if errBefore == nil && errAfter == nil && afterReport.Totals.Impressions > 0 && beforeReport.Totals.Impressions > 0 {
			if afterReport.Totals.Clicks > beforeReport.Totals.Clicks && afterReport.Totals.CTR >= beforeReport.Totals.CTR {
				outcome = "improved_correlated"
				notes += fmt.Sprintf(" | GSC correlated change: clicks %d->%d (correlation only, not standalone causation)", beforeReport.Totals.Clicks, afterReport.Totals.Clicks)
			} else if float64(afterReport.Totals.Clicks) < float64(beforeReport.Totals.Clicks)*0.6 && beforeReport.Totals.Clicks >= 10 {
				outcome = "regressed"
				regressed = true
				notes += fmt.Sprintf(" | GSC click drop observed %d->%d", beforeReport.Totals.Clicks, afterReport.Totals.Clicks)
			}
		} else if time.Since(imp.CreatedAt) < time.Duration(imp.EvaluationWindowDays)*24*time.Hour && snap.Healthy {
			// Live technical check passed, GSC window still maturing if early
			outcome = "neutral"
			notes += " | Technical health verified; waiting full GSC comparison window"
		}

		if err := m.store.UpdateChangeImpactEvaluation(ctx, imp.ID, string(obsBytes), string(gscBeforeJSON), string(gscAfterJSON), regressed, outcome, notes); err == nil {
			evaluated++
		}
	}
	return evaluated, nil
}
