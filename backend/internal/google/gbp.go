package google

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type gbpAccountsResponse struct {
	Accounts []struct {
		Name        string `json:"name"`
		AccountName string `json:"accountName"`
		Type        string `json:"type"`
	} `json:"accounts"`
}

type gbpLocationsResponse struct {
	Locations []struct {
		Name       string `json:"name"`
		Title      string `json:"title"`
		WebsiteURI string `json:"websiteUri"`
		Metadata   struct {
			HasVoiceOfMerchant bool `json:"hasVoiceOfMerchant"`
		} `json:"metadata"`
	} `json:"locations"`
}

// GBPSyncResult describes verified Business Profile sync results or honest pending-approval status.
type GBPSyncResult struct {
	AccessStatus string                 `json:"access_status"`
	Message      string                 `json:"message"`
	Locations    []db.GBPLocationRecord `json:"locations"`
}

// SyncGBPLocations probes Google Business Profile API eligibility and stores verified locations when permitted.
// If Google rejects with 403/429 (0 QPM unapproved project quota), it records pending_approval without inventing metrics.
func (s *Service) SyncGBPLocations(ctx context.Context, siteID uint64) (GBPSyncResult, error) {
	_, token, err := s.ensureAccessToken(ctx, siteID, db.ProviderGBP)
	if err != nil {
		return GBPSyncResult{}, err
	}

	var accResp gbpAccountsResponse
	status, err := s.doAuthorizedJSON(ctx, http.MethodGet, s.endpoints.GBPAccountAPI+"/accounts", token, nil, &accResp)
	_ = s.store.IncrementAPIQuota(ctx, db.ProviderGBP, siteID, time.Now().UTC(), 1, 0, status == http.StatusTooManyRequests)
	if err != nil {
		if isGBPPendingApproval(status, err) {
			_ = s.store.UpdateOAuthStatus(ctx, siteID, db.ProviderGBP, "pending_approval", "Google Business Profile API access pending Google Basic Access approval (0 QPM)")
			_ = s.store.UpsertGBPLocation(ctx, db.GBPLocationRecord{
				SiteID:             siteID,
				LocationName:       "Pending Business Profile API Approval",
				LocationResourceID: "pending",
				VerificationStatus: "unknown",
				APIAccessStatus:    "pending_approval",
			})
			return GBPSyncResult{
				AccessStatus: "pending_approval",
				Message:      "Google Business Profile API returned quota/permission denial (0 QPM). Request Basic Access in Google Cloud after 60+ days of profile verification.",
				Locations:    []db.GBPLocationRecord{},
			}, ErrPendingApproval
		}
		return GBPSyncResult{}, classifyGoogleError(status, err)
	}

	now := time.Now().UTC()
	saved := []db.GBPLocationRecord{}
	for _, acc := range accResp.Accounts {
		locEndpoint := fmt.Sprintf("%s/%s/locations?readMask=name,title,websiteUri,metadata",
			s.endpoints.GBPInfoAPI, strings.TrimLeft(acc.Name, "/"))
		var locResp gbpLocationsResponse
		locStatus, locErr := s.doAuthorizedJSON(ctx, http.MethodGet, locEndpoint, token, nil, &locResp)
		_ = s.store.IncrementAPIQuota(ctx, db.ProviderGBP, siteID, now, 1, 0, locStatus == http.StatusTooManyRequests)
		if locErr != nil {
			if isGBPPendingApproval(locStatus, locErr) {
				_ = s.store.UpdateOAuthStatus(ctx, siteID, db.ProviderGBP, "pending_approval", "GBP Business Information API awaiting approval")
				return GBPSyncResult{
					AccessStatus: "pending_approval",
					Message:      "GBP Business Information API quota is 0 QPM pending Google approval.",
					Locations:    saved,
				}, ErrPendingApproval
			}
			return GBPSyncResult{}, classifyGoogleError(locStatus, locErr)
		}

		for _, loc := range locResp.Locations {
			metaRaw, _ := json.Marshal(map[string]any{
				"account":               acc.Name,
				"website_uri":           loc.WebsiteURI,
				"has_voice_of_merchant": loc.Metadata.HasVoiceOfMerchant,
			})
			verStatus := "unverified"
			if loc.Metadata.HasVoiceOfMerchant {
				verStatus = "verified"
			}
			rec := db.GBPLocationRecord{
				SiteID:             siteID,
				LocationName:       loc.Title,
				LocationResourceID: loc.Name,
				VerificationStatus: verStatus,
				APIAccessStatus:    "approved",
				MetadataJSON:       string(metaRaw),
				LastSyncedAt:       &now,
			}
			if err := s.store.UpsertGBPLocation(ctx, rec); err != nil {
				return GBPSyncResult{}, err
			}
			saved = append(saved, rec)
		}
	}

	_ = s.store.UpdateOAuthStatus(ctx, siteID, db.ProviderGBP, "connected", "")
	return GBPSyncResult{
		AccessStatus: "approved",
		Message:      "Synced verified Google Business Profile locations.",
		Locations:    saved,
	}, nil
}

// GetGBPAccessToken returns a refreshed official GBP access token if the user connected GBP OAuth.
func (s *Service) GetGBPAccessToken(ctx context.Context, siteID uint64) (string, error) {
	if s == nil {
		return "", errors.New("google service unavailable")
	}
	_, tok, err := s.ensureAccessToken(ctx, siteID, db.ProviderGBP)
	return tok, err
}

func isGBPPendingApproval(status int, err error) bool {
	if status == http.StatusForbidden || status == http.StatusTooManyRequests {
		var apiErr *googleAPIError
		if errors.As(err, &apiErr) {
			bodyLower := strings.ToLower(apiErr.Body)
			if strings.Contains(bodyLower, "quota") || strings.Contains(bodyLower, "permission") || strings.Contains(bodyLower, "not enabled") || status == http.StatusTooManyRequests {
				return true
			}
		}
		return status == http.StatusForbidden
	}
	return false
}
