package google

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// GA4Property represents an accessible Google Analytics 4 property.
type GA4Property struct {
	Property    string `json:"property"`
	DisplayName string `json:"display_name"`
}

type ga4AccountSummariesResponse struct {
	AccountSummaries []struct {
		PropertySummaries []struct {
			Property    string `json:"property"`
			DisplayName string `json:"displayName"`
		} `json:"propertySummaries"`
	} `json:"accountSummaries"`
}

type ga4RunReportRequest struct {
	DateRanges []struct {
		StartDate string `json:"startDate"`
		EndDate   string `json:"endDate"`
	} `json:"dateRanges"`
	Dimensions []struct {
		Name string `json:"name"`
	} `json:"dimensions"`
	Metrics []struct {
		Name string `json:"name"`
	} `json:"metrics"`
	DimensionFilter *struct {
		Filter struct {
			FieldName    string `json:"fieldName"`
			StringFilter struct {
				MatchType string `json:"matchType"`
				Value     string `json:"value"`
			} `json:"stringFilter"`
		} `json:"filter"`
	} `json:"dimensionFilter,omitempty"`
	Limit int `json:"limit"`
}

type ga4RunReportResponse struct {
	Rows []struct {
		DimensionValues []struct {
			Value string `json:"value"`
		} `json:"dimensionValues"`
		MetricValues []struct {
			Value string `json:"value"`
		} `json:"metricValues"`
	} `json:"rows"`
	PropertyQuota *struct {
		TokensPerDay *struct {
			Consumed int `json:"consumed"`
		} `json:"tokensPerDay"`
	} `json:"propertyQuota,omitempty"`
}

// ListGA4Properties discovers GA4 properties accessible to the authorized user.
func (s *Service) ListGA4Properties(ctx context.Context, siteID uint64) ([]GA4Property, error) {
	_, token, err := s.ensureAccessToken(ctx, siteID, db.ProviderGA4)
	if err != nil {
		return nil, err
	}

	var resp ga4AccountSummariesResponse
	status, err := s.doAuthorizedJSON(ctx, http.MethodGet, s.endpoints.GA4AdminAPI+"/accountSummaries", token, nil, &resp)
	_ = s.store.IncrementAPIQuota(ctx, db.ProviderGA4, siteID, time.Now().UTC(), 1, 0, status == http.StatusTooManyRequests)
	if err != nil {
		return nil, classifyGoogleError(status, err)
	}

	out := []GA4Property{}
	for _, acc := range resp.AccountSummaries {
		for _, prop := range acc.PropertySummaries {
			out = append(out, GA4Property{
				Property:    prop.Property,
				DisplayName: prop.DisplayName,
			})
		}
	}
	return out, nil
}

// SelectGA4Property sets the GA4 property ID (e.g., properties/123456) for optional analytics sync.
func (s *Service) SelectGA4Property(ctx context.Context, siteID uint64, propertyURI string) error {
	trimmed := strings.TrimSpace(propertyURI)
	if !strings.HasPrefix(trimmed, "properties/") {
		return fmt.Errorf("GA4 property must start with 'properties/'")
	}
	return s.store.UpdateOAuthProperty(ctx, siteID, db.ProviderGA4, trimmed)
}

// SyncGA4OrganicLandingPages fetches optional Organic Search landing page performance via GA4 Data API v1beta.
func (s *Service) SyncGA4OrganicLandingPages(ctx context.Context, siteID uint64, days int) (int, error) {
	if days <= 0 || days > 90 {
		days = 28
	}
	conn, token, err := s.ensureAccessToken(ctx, siteID, db.ProviderGA4)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(conn.PropertyURI) == "" {
		return 0, ErrPropertyNotSet
	}

	now := time.Now().UTC()
	quota, err := s.store.GetAPIQuotaUsage(ctx, db.ProviderGA4, siteID, now)
	if err != nil {
		return 0, err
	}
	if quota.RequestsCount >= DailyGA4RequestSoftCap {
		return 0, ErrQuotaExceeded
	}

	endDate := now.AddDate(0, 0, -1).Truncate(24 * time.Hour)
	startDate := endDate.AddDate(0, 0, -days)

	reqBody := ga4RunReportRequest{
		Limit: 1000,
	}
	reqBody.DateRanges = append(reqBody.DateRanges, struct {
		StartDate string `json:"startDate"`
		EndDate   string `json:"endDate"`
	}{
		StartDate: startDate.Format("2006-01-02"),
		EndDate:   endDate.Format("2006-01-02"),
	})
	for _, dim := range []string{"date", "landingPagePlusQueryString", "sessionDefaultChannelGroup"} {
		reqBody.Dimensions = append(reqBody.Dimensions, struct {
			Name string `json:"name"`
		}{Name: dim})
	}
	for _, met := range []string{"sessions", "engagedSessions", "engagementRate", "conversions"} {
		reqBody.Metrics = append(reqBody.Metrics, struct {
			Name string `json:"name"`
		}{Name: met})
	}
	reqBody.DimensionFilter = &struct {
		Filter struct {
			FieldName    string `json:"fieldName"`
			StringFilter struct {
				MatchType string `json:"matchType"`
				Value     string `json:"value"`
			} `json:"stringFilter"`
		} `json:"filter"`
	}{}
	reqBody.DimensionFilter.Filter.FieldName = "sessionDefaultChannelGroup"
	reqBody.DimensionFilter.Filter.StringFilter.MatchType = "EXACT"
	reqBody.DimensionFilter.Filter.StringFilter.Value = "Organic Search"

	endpoint := fmt.Sprintf("%s/%s:runReport", s.endpoints.GA4DataAPI, strings.TrimLeft(conn.PropertyURI, "/"))
	var resp ga4RunReportResponse
	status, err := s.doAuthorizedJSON(ctx, http.MethodPost, endpoint, token, reqBody, &resp)

	var consumed uint32
	if resp.PropertyQuota != nil && resp.PropertyQuota.TokensPerDay != nil && resp.PropertyQuota.TokensPerDay.Consumed > 0 {
		consumed = uint32(resp.PropertyQuota.TokensPerDay.Consumed) // #nosec G115 -- guarded > 0
	}
	_ = s.store.IncrementAPIQuota(ctx, db.ProviderGA4, siteID, now, 1, consumed, status == http.StatusTooManyRequests)
	if err != nil {
		return 0, classifyGoogleError(status, err)
	}

	batch := make([]db.GA4MetricInput, 0, len(resp.Rows))
	for _, row := range resp.Rows {
		if len(row.DimensionValues) < 3 || len(row.MetricValues) < 4 {
			continue
		}
		d, parseErr := time.Parse("20060102", row.DimensionValues[0].Value)
		if parseErr != nil {
			continue
		}
		sessions, _ := strconv.ParseUint(row.MetricValues[0].Value, 10, 32)
		engaged, _ := strconv.ParseUint(row.MetricValues[1].Value, 10, 32)
		rate, _ := strconv.ParseFloat(row.MetricValues[2].Value, 64)
		conv, _ := strconv.ParseFloat(row.MetricValues[3].Value, 64)
		batch = append(batch, db.GA4MetricInput{
			MetricDate:      d,
			LandingPage:     row.DimensionValues[1].Value,
			ChannelGroup:    row.DimensionValues[2].Value,
			Sessions:        uint32(sessions),
			EngagedSessions: uint32(engaged),
			EngagementRate:  rate,
			Conversions:     clampUint32(conv),
		})
	}
	if err := s.store.UpsertGA4DailyMetrics(ctx, siteID, batch); err != nil {
		return 0, err
	}
	_ = s.store.UpsertSyncCursor(ctx, siteID, db.ProviderGA4, "organic_landing_pages", &endDate, "succeeded", "")
	return len(batch), nil
}
