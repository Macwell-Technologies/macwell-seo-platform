package google

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// GSCProperty represents a verified or accessible Search Console property.
type GSCProperty struct {
	SiteURL         string `json:"site_url"`
	PermissionLevel string `json:"permission_level"`
}

type gscSitesResponse struct {
	SiteEntry []struct {
		SiteURL         string `json:"siteUrl"`
		PermissionLevel string `json:"permissionLevel"`
	} `json:"siteEntry"`
}

type gscQueryRequest struct {
	StartDate  string   `json:"startDate"`
	EndDate    string   `json:"endDate"`
	Dimensions []string `json:"dimensions"`
	RowLimit   int      `json:"rowLimit"`
	StartRow   int      `json:"startRow"`
}

type gscQueryResponse struct {
	Rows []struct {
		Keys        []string `json:"keys"`
		Clicks      float64  `json:"clicks"`
		Impressions float64  `json:"impressions"`
		CTR         float64  `json:"ctr"`
		Position    float64  `json:"position"`
	} `json:"rows"`
}

type gscSitemapsResponse struct {
	Sitemap []struct {
		Path           string `json:"path"`
		IsPending      bool   `json:"isPending"`
		IsSitemapsIdx  bool   `json:"isSitemapsIndex"`
		Warnings       string `json:"warnings"`
		Errors         string `json:"errors"`
		LastSubmitted  string `json:"lastSubmitted"`
		LastDownloaded string `json:"lastDownloaded"`
	} `json:"sitemap"`
}

type gscInspectRequest struct {
	InspectionURL string `json:"inspectionUrl"`
	SiteURL       string `json:"siteUrl"`
	LanguageCode  string `json:"languageCode"`
}

type gscInspectResponse struct {
	InspectionResult struct {
		IndexStatusResult struct {
			Verdict         string `json:"verdict"`
			CoverageState   string `json:"coverageState"`
			IndexingState   string `json:"indexingState"`
			RobotsTxtState  string `json:"robotsTxtState"`
			PageFetchState  string `json:"pageFetchState"`
			GoogleCanonical string `json:"googleCanonical"`
			UserCanonical   string `json:"userCanonical"`
			LastCrawlTime   string `json:"lastCrawlTime"`
		} `json:"indexStatusResult"`
	} `json:"inspectionResult"`
}

// GSCSyncResult summarizes an incremental Search Console sync operation.
type GSCSyncResult struct {
	StartDate    string `json:"start_date"`
	EndDate      string `json:"end_date"`
	RowsSynced   int    `json:"rows_synced"`
	SitemapsSync int    `json:"sitemaps_synced"`
}

// ListGSCProperties fetches Search Console properties visible to the authorized Google user.
func (s *Service) ListGSCProperties(ctx context.Context, siteID uint64) ([]GSCProperty, error) {
	_, token, err := s.ensureAccessToken(ctx, siteID, db.ProviderGSC)
	if err != nil {
		return nil, err
	}

	var resp gscSitesResponse
	status, err := s.doAuthorizedJSON(ctx, http.MethodGet, s.endpoints.WebmastersAPI+"/sites", token, nil, &resp)
	_ = s.store.IncrementAPIQuota(ctx, db.ProviderGSC, siteID, time.Now().UTC(), 1, 0, status == http.StatusTooManyRequests)
	if err != nil {
		return nil, classifyGoogleError(status, err)
	}

	out := make([]GSCProperty, 0, len(resp.SiteEntry))
	for _, entry := range resp.SiteEntry {
		out = append(out, GSCProperty{
			SiteURL:         entry.SiteURL,
			PermissionLevel: entry.PermissionLevel,
		})
	}
	return out, nil
}

// SelectGSCProperty saves the chosen Search Console property URI for a monitored site.
func (s *Service) SelectGSCProperty(ctx context.Context, siteID uint64, propertyURI string) error {
	trimmed := strings.TrimSpace(propertyURI)
	if trimmed == "" {
		return errors.New("property_uri is required")
	}
	return s.store.UpdateOAuthProperty(ctx, siteID, db.ProviderGSC, trimmed)
}

// SyncGSCIncremental fetches Search Analytics and Sitemaps incrementally since the stored sync cursor.
func (s *Service) SyncGSCIncremental(ctx context.Context, siteID uint64) (GSCSyncResult, error) {
	conn, token, err := s.ensureAccessToken(ctx, siteID, db.ProviderGSC)
	if err != nil {
		return GSCSyncResult{}, err
	}
	if strings.TrimSpace(conn.PropertyURI) == "" {
		return GSCSyncResult{}, ErrPropertyNotSet
	}

	now := time.Now().UTC()
	endDate := now.AddDate(0, 0, -1).Truncate(24 * time.Hour)
	startDate := endDate.AddDate(0, 0, -28)

	if cursor, cErr := s.store.GetSyncCursor(ctx, siteID, db.ProviderGSC, "search_analytics"); cErr == nil && cursor.LastSyncedDate != nil {
		// Re-fetch a 3-day overlap window because GSC finalizes recent search data asynchronously.
		candidate := cursor.LastSyncedDate.AddDate(0, 0, -3).Truncate(24 * time.Hour)
		if candidate.After(startDate) {
			startDate = candidate
		}
	}
	if startDate.After(endDate) {
		startDate = endDate.AddDate(0, 0, -3)
	}

	_ = s.store.UpsertSyncCursor(ctx, siteID, db.ProviderGSC, "search_analytics", nil, "running", "")

	const rowLimit = 25000
	startRow := 0
	totalRows := 0
	siteKey := url.PathEscape(conn.PropertyURI)
	endpoint := fmt.Sprintf("%s/sites/%s/searchAnalytics/query", s.endpoints.WebmastersAPI, siteKey)

	for page := 0; page < MaxAnalyticsPagesPerSync; page++ {
		reqBody := gscQueryRequest{
			StartDate:  startDate.Format("2006-01-02"),
			EndDate:    endDate.Format("2006-01-02"),
			Dimensions: []string{"date", "query", "page", "country", "device"},
			RowLimit:   rowLimit,
			StartRow:   startRow,
		}
		var resp gscQueryResponse
		status, err := s.doAuthorizedJSON(ctx, http.MethodPost, endpoint, token, reqBody, &resp)
		_ = s.store.IncrementAPIQuota(ctx, db.ProviderGSC, siteID, now, 1, 0, status == http.StatusTooManyRequests)
		if err != nil {
			_ = s.store.UpsertSyncCursor(ctx, siteID, db.ProviderGSC, "search_analytics", nil, "failed", err.Error())
			return GSCSyncResult{}, classifyGoogleError(status, err)
		}
		if len(resp.Rows) == 0 {
			break
		}

		batch := make([]db.GSCDailyMetricInput, 0, len(resp.Rows))
		for _, r := range resp.Rows {
			if len(r.Keys) < 5 {
				continue
			}
			d, parseErr := time.Parse("2006-01-02", r.Keys[0])
			if parseErr != nil {
				continue
			}
			batch = append(batch, db.GSCDailyMetricInput{
				MetricDate:  d,
				QueryText:   r.Keys[1],
				PageURL:     r.Keys[2],
				Country:     r.Keys[3],
				Device:      r.Keys[4],
				Clicks:      clampUint32(r.Clicks),
				Impressions: clampUint32(r.Impressions),
				CTR:         r.CTR,
				Position:    r.Position,
			})
		}

		if err := s.store.UpsertGSCDailyMetrics(ctx, siteID, batch); err != nil {
			_ = s.store.UpsertSyncCursor(ctx, siteID, db.ProviderGSC, "search_analytics", nil, "failed", err.Error())
			return GSCSyncResult{}, err
		}
		totalRows += len(batch)
		if len(resp.Rows) < rowLimit {
			break
		}
		startRow += rowLimit
	}

	_ = s.store.UpsertSyncCursor(ctx, siteID, db.ProviderGSC, "search_analytics", &endDate, "succeeded", "")

	sitemapsCount, _ := s.syncGSCSitemapsWithToken(ctx, siteID, conn.PropertyURI, token)
	return GSCSyncResult{
		StartDate:    startDate.Format("2006-01-02"),
		EndDate:      endDate.Format("2006-01-02"),
		RowsSynced:   totalRows,
		SitemapsSync: sitemapsCount,
	}, nil
}

func (s *Service) syncGSCSitemapsWithToken(ctx context.Context, siteID uint64, propertyURI, token string) (int, error) {
	endpoint := fmt.Sprintf("%s/sites/%s/sitemaps", s.endpoints.WebmastersAPI, url.PathEscape(propertyURI))
	var resp gscSitemapsResponse
	status, err := s.doAuthorizedJSON(ctx, http.MethodGet, endpoint, token, nil, &resp)
	_ = s.store.IncrementAPIQuota(ctx, db.ProviderGSC, siteID, time.Now().UTC(), 1, 0, status == http.StatusTooManyRequests)
	if err != nil {
		return 0, classifyGoogleError(status, err)
	}

	for _, sm := range resp.Sitemap {
		rec := db.GSCSitemapRecord{
			SiteID:         siteID,
			FeedPath:       sm.Path,
			IsPending:      sm.IsPending,
			IsSitemapIndex: sm.IsSitemapsIdx,
			WarningsCount:  parseCountStr(sm.Warnings),
			ErrorsCount:    parseCountStr(sm.Errors),
		}
		if t, ok := parseRFC3339Ptr(sm.LastSubmitted); ok {
			rec.LastSubmittedAt = t
		}
		if t, ok := parseRFC3339Ptr(sm.LastDownloaded); ok {
			rec.LastDownloadedAt = t
		}
		if err := s.store.UpsertGSCSitemap(ctx, rec); err != nil {
			return 0, err
		}
	}
	return len(resp.Sitemap), nil
}

// SubmitSitemap submits a sitemap URL to Google Search Console (requires write scope).
func (s *Service) SubmitSitemap(ctx context.Context, siteID uint64, feedPath string) error {
	conn, token, err := s.ensureAccessToken(ctx, siteID, db.ProviderGSC)
	if err != nil {
		return err
	}
	if strings.TrimSpace(conn.PropertyURI) == "" {
		return ErrPropertyNotSet
	}

	site, err := s.store.GetSiteByID(ctx, siteID)
	if err != nil {
		return err
	}
	u, err := url.Parse(feedPath)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Hostname(), site.Domain) {
		return fmt.Errorf("sitemap URL must match verified site domain %s", site.Domain)
	}

	endpoint := fmt.Sprintf("%s/sites/%s/sitemaps/%s",
		s.endpoints.WebmastersAPI, url.PathEscape(conn.PropertyURI), url.PathEscape(feedPath))
	status, err := s.doAuthorizedJSON(ctx, http.MethodPut, endpoint, token, nil, nil)
	_ = s.store.IncrementAPIQuota(ctx, db.ProviderGSC, siteID, time.Now().UTC(), 1, 0, status == http.StatusTooManyRequests)
	if err != nil {
		return classifyGoogleError(status, err)
	}

	_, _ = s.syncGSCSitemapsWithToken(ctx, siteID, conn.PropertyURI, token)
	return nil
}

// InspectURL queries Google's URL Inspection API while enforcing per-site daily quota caps.
func (s *Service) InspectURL(ctx context.Context, siteID uint64, inspectionURL string) (db.GSCURLInspectionRecord, error) {
	conn, token, err := s.ensureAccessToken(ctx, siteID, db.ProviderGSC)
	if err != nil {
		return db.GSCURLInspectionRecord{}, err
	}
	if strings.TrimSpace(conn.PropertyURI) == "" {
		return db.GSCURLInspectionRecord{}, ErrPropertyNotSet
	}

	site, err := s.store.GetSiteByID(ctx, siteID)
	if err != nil {
		return db.GSCURLInspectionRecord{}, err
	}
	parsed, err := url.Parse(inspectionURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.EqualFold(parsed.Hostname(), site.Domain) {
		return db.GSCURLInspectionRecord{}, fmt.Errorf("inspection URL must belong to monitored domain %s", site.Domain)
	}

	now := time.Now().UTC()
	quota, err := s.store.GetAPIQuotaUsage(ctx, "gsc_url_inspection", siteID, now)
	if err != nil {
		return db.GSCURLInspectionRecord{}, err
	}
	if quota.RequestsCount >= DailyURLInspectionSoftCap {
		return db.GSCURLInspectionRecord{}, ErrQuotaExceeded
	}

	reqBody := gscInspectRequest{
		InspectionURL: inspectionURL,
		SiteURL:       conn.PropertyURI,
		LanguageCode:  "en-US",
	}
	var resp gscInspectResponse
	status, err := s.doAuthorizedJSON(ctx, http.MethodPost, s.endpoints.SearchConsole+"/urlInspection/index:inspect", token, reqBody, &resp)
	_ = s.store.IncrementAPIQuota(ctx, "gsc_url_inspection", siteID, now, 1, 0, status == http.StatusTooManyRequests)
	if err != nil {
		return db.GSCURLInspectionRecord{}, classifyGoogleError(status, err)
	}

	idx := resp.InspectionResult.IndexStatusResult
	rec := db.GSCURLInspectionRecord{
		SiteID:          siteID,
		InspectedURL:    inspectionURL,
		Verdict:         idx.Verdict,
		CoverageState:   idx.CoverageState,
		IndexingState:   idx.IndexingState,
		RobotsTxtState:  idx.RobotsTxtState,
		PageFetchState:  idx.PageFetchState,
		GoogleCanonical: idx.GoogleCanonical,
		UserCanonical:   idx.UserCanonical,
	}
	if t, ok := parseRFC3339Ptr(idx.LastCrawlTime); ok {
		rec.LastCrawlTime = t
	}
	if err := s.store.UpsertGSCURLInspection(ctx, rec); err != nil {
		return db.GSCURLInspectionRecord{}, err
	}
	return rec, nil
}

func classifyGoogleError(status int, err error) error {
	if status == http.StatusTooManyRequests {
		return fmt.Errorf("%w: %v", ErrQuotaExceeded, err)
	}
	if status == http.StatusUnauthorized {
		return fmt.Errorf("%w: %v", ErrNotConnected, err)
	}
	return err
}

func clampUint32(v float64) uint32 {
	if v <= 0 {
		return 0
	}
	if v >= float64(^uint32(0)) {
		return ^uint32(0)
	}
	return uint32(v)
}

func parseCountStr(raw string) uint32 {
	var n uint32
	_, _ = fmt.Sscanf(strings.TrimSpace(raw), "%d", &n)
	return n
}

func parseRFC3339Ptr(raw string) (*time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, false
	}
	utc := t.UTC()
	return &utc, true
}
