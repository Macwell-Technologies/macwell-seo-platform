package social

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/policy"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
)

const maxSocialResponseBytes = 256 * 1024

// ChannelCredentialPayload holds sensitive tokens encrypted inside social_channels.config_encrypted.
type ChannelCredentialPayload struct {
	AccessToken string `json:"access_token"`
}

// ChannelPublishResult records the per-platform outcome of a distribution attempt.
type ChannelPublishResult struct {
	Platform        string `json:"platform"`
	Status          string `json:"status"` // published | ready_to_post | setup_required | failed
	Mode            string `json:"mode"`   // official_api | manual_copy
	ExternalPostID  string `json:"external_post_id,omitempty"`
	ExternalPostURL string `json:"external_post_url,omitempty"`
	Message         string `json:"message"`
	UpdatedAt       string `json:"updated_at"`
}

// Service coordinates channel configuration, AI/deterministic copy adaptation, peer review,
// and direct API or copy-ready publishing across Macwell Technologies' platforms.
type Service struct {
	cfg        config.Config
	store      db.Store
	llm        *llm.Client
	google     *google.Service
	log        *slog.Logger
	httpClient *http.Client
	endpoints  Endpoints
}

// Endpoints holds official platform API bases (configurable for unit tests via httptest).
type Endpoints struct {
	LinkedInBase  string
	MetaGraphBase string
	XBase         string
	GitHubBase    string
	GBPPostBase   string
}

func defaultEndpoints() Endpoints {
	return Endpoints{
		LinkedInBase:  "https://api.linkedin.com",
		MetaGraphBase: "https://graph.facebook.com/v21.0",
		XBase:         "https://api.x.com",
		GitHubBase:    "https://api.github.com",
		GBPPostBase:   "https://mybusiness.googleapis.com/v4",
	}
}

// NewService constructs a multi-platform social publisher service.
func NewService(cfg config.Config, store db.Store, llmClient *llm.Client, googleSvc *google.Service, log *slog.Logger) *Service {
	return &Service{
		cfg:        cfg,
		store:      store,
		llm:        llmClient,
		google:     googleSvc,
		log:        log,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		endpoints:  defaultEndpoints(),
	}
}

// WithEndpointsForTest overrides API endpoints strictly inside automated tests.
func (s *Service) WithEndpointsForTest(ep Endpoints) *Service {
	if ep.LinkedInBase != "" {
		s.endpoints.LinkedInBase = strings.TrimRight(ep.LinkedInBase, "/")
	}
	if ep.MetaGraphBase != "" {
		s.endpoints.MetaGraphBase = strings.TrimRight(ep.MetaGraphBase, "/")
	}
	if ep.XBase != "" {
		s.endpoints.XBase = strings.TrimRight(ep.XBase, "/")
	}
	if ep.GitHubBase != "" {
		s.endpoints.GitHubBase = strings.TrimRight(ep.GitHubBase, "/")
	}
	if ep.GBPPostBase != "" {
		s.endpoints.GBPPostBase = strings.TrimRight(ep.GBPPostBase, "/")
	}
	return s
}

// EncryptToken encrypts an API access token using TOKEN_ENCRYPTION_KEY (AES-256-GCM).
func (s *Service) EncryptToken(rawToken string) (string, error) {
	key, err := crypto.ParseHexKey(s.cfg.TokenEncryptionKey)
	if err != nil {
		return "", fmt.Errorf("invalid encryption key: %w", err)
	}
	raw, err := json.Marshal(ChannelCredentialPayload{AccessToken: strings.TrimSpace(rawToken)})
	if err != nil {
		return "", err
	}
	return crypto.EncryptGCM(key, raw)
}

func (s *Service) decryptToken(encoded string) (string, error) {
	if strings.TrimSpace(encoded) == "" {
		return "", errors.New("channel API token not configured")
	}
	key, err := crypto.ParseHexKey(s.cfg.TokenEncryptionKey)
	if err != nil {
		return "", fmt.Errorf("invalid encryption key: %w", err)
	}
	plain, err := crypto.DecryptGCM(key, encoded)
	if err != nil {
		return "", fmt.Errorf("decrypt channel credentials: %w", err)
	}
	var payload ChannelCredentialPayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return "", err
	}
	if strings.TrimSpace(payload.AccessToken) == "" {
		return "", errors.New("empty decrypted token")
	}
	return strings.TrimSpace(payload.AccessToken), nil
}

// AdaptVariants generates factual, platform-specific post variants using configured LLM providers
// with deterministic fallbacks when AI is unavailable.
func (s *Service) AdaptVariants(ctx context.Context, site db.SiteRecord, title, baseContent, linkURL string, platforms []string) (map[string]string, string, error) {
	if len(platforms) == 0 {
		platforms = []string{"google_business_profile", "linkedin", "instagram", "facebook", "x", "github", "clutch"}
	}
	out := deterministicVariants(site, title, baseContent, linkURL, platforms)
	modelUsed := "deterministic-formatter"

	if s.llm == nil || !s.llm.IsConfigured() {
		return out, modelUsed, nil
	}

	taskPrompt := `Adapt ONE factual announcement for Macwell Technologies (software engineering company in Amreli, Gujarat, India) into tailored copy per requested social/directory platform. Never invent client counts, testimonials, prices, or awards. Keep "x" <= 260 characters including link. Output ONLY valid JSON object mapping platform keys to post strings.`
	input := fmt.Sprintf("Website: %s\nPlatforms: %s\nHeadline: %s\nCore Message: %s\nLink: %s",
		site.BaseURL, strings.Join(platforms, ", "), title, baseContent, linkURL)
	siteID := site.ID
	res, err := s.llm.AnalyzeUntrustedSEOData(ctx, &siteID, "social_post_adapt", taskPrompt, input)
	if err != nil {
		return out, modelUsed, nil
	}
	modelUsed = res.ModelUsed

	cleaned := strings.TrimSpace(res.Content)
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	var aiMap map[string]string
	if json.Unmarshal([]byte(strings.TrimSpace(cleaned)), &aiMap) == nil {
		for _, p := range platforms {
			pKey := strings.ToLower(strings.TrimSpace(p))
			if txt := strings.TrimSpace(aiMap[pKey]); txt != "" && !policy.DetectPromptInjection(txt) {
				if pKey == "x" {
					txt = trimRunes(txt, 280)
				}
				out[pKey] = txt
			}
		}
	}
	return out, modelUsed, nil
}

// PublishPost checks safety/peer review, publishes via official APIs for active API channels,
// and prepares copy-ready drafts for manual or unconfigured platforms without fabricating delivery.
func (s *Service) PublishPost(ctx context.Context, site db.SiteRecord, post db.SocialPostRecord, platformsOverride []string) (db.SocialPostRecord, map[string]ChannelPublishResult, error) {
	targets := parseStringSlice(post.TargetPlatformsJSON)
	if len(platformsOverride) > 0 {
		targets = platformsOverride
	}
	if len(targets) == 0 {
		return post, nil, errors.New("at least one target platform is required")
	}

	variants := parseStringMap(post.PlatformVariantsJSON)
	channels, err := s.store.ListSocialChannels(ctx, site.ID)
	if err != nil {
		return post, nil, err
	}
	chMap := map[string]db.SocialChannelRecord{}
	for _, c := range channels {
		chMap[c.Platform] = c
	}

	// Safety + cross-model peer review gate before publishing externally.
	combinedPreview := post.Title + "\n" + post.BaseContent
	for _, p := range targets {
		if v := strings.TrimSpace(variants[p]); v != "" {
			combinedPreview += "\n[" + p + "] " + v
		}
	}
	peerStatus := "approved"
	peerNotes := "Deterministic safety checks passed."
	if s.llm != nil {
		siteIDCopy := site.ID
		rev := s.llm.PeerReviewChange(ctx, &siteIDCopy, s.cfg.LiteLLMModel, "social_distribution", strings.Join(targets, ", "), combinedPreview, post.BaseContent)
		if !rev.Approved {
			updated, _ := s.store.UpdateSocialPost(ctx, post.ID, "failed", "rejected", rev.Notes, "", "", nil)
			return updated, nil, fmt.Errorf("blocked by peer review (%s): %s", rev.ReviewerModel, rev.Notes)
		}
		peerNotes = fmt.Sprintf("%s (%s): %s", rev.Verdict, rev.ReviewerModel, rev.Notes)
	} else if policy.DetectPromptInjection(combinedPreview) {
		updated, _ := s.store.UpdateSocialPost(ctx, post.ID, "failed", "rejected", "Rejected by deterministic safety guard", "", "", nil)
		return updated, nil, errors.New("blocked unsafe post content")
	}

	results := parseResultMap(post.PublishResultsJSON)
	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)

	apiPublishedCount := 0
	apiFailedCount := 0
	manualReadyCount := 0
	var publishedAt *time.Time

	for _, rawPlat := range targets {
		plat := strings.ToLower(strings.TrimSpace(rawPlat))
		ch, ok := chMap[plat]
		if !ok {
			results[plat] = ChannelPublishResult{
				Platform: plat, Status: "setup_required", Mode: "manual_copy",
				Message: "Channel is not configured yet for this site.", UpdatedAt: nowStr,
			}
			continue
		}
		if !ch.IsEnabled {
			results[plat] = ChannelPublishResult{
				Platform: plat, Status: "setup_required", Mode: ch.PublishMode,
				Message: "Channel is paused/disabled in Channel settings.", UpdatedAt: nowStr,
			}
			continue
		}

		body := strings.TrimSpace(variants[plat])
		if body == "" {
			body = formatSingleVariant(plat, post.Title, post.BaseContent, post.LinkURL)
			variants[plat] = body
		}

		if plat == "clutch" {
			results[plat] = ChannelPublishResult{
				Platform: plat, Status: "ready_to_post", Mode: "manual_copy",
				ExternalPostURL: ch.ProfileURL,
				Message:         "Clutch does not provide a public posting API. Copy the adapted update and publish directly on Clutch.",
				UpdatedAt:       nowStr,
			}
			manualReadyCount++
			continue
		}

		res := s.publishToPlatformAPI(ctx, site, ch, post.Title, body, post.LinkURL, post.ImageURL, nowStr)
		results[plat] = res
		switch res.Status {
		case "published":
			apiPublishedCount++
			t := now
			publishedAt = &t
			_ = s.store.UpdateSocialChannelPublishState(ctx, site.ID, plat, "published", "", &t)
		case "failed":
			apiFailedCount++
			_ = s.store.UpdateSocialChannelPublishState(ctx, site.ID, plat, "failed", res.Message, nil)
		default:
			manualReadyCount++
		}
	}

	finalStatus := "ready"
	if apiPublishedCount > 0 && apiFailedCount == 0 && manualReadyCount == 0 {
		finalStatus = "published"
	} else if apiPublishedCount > 0 {
		finalStatus = "partially_published"
	} else if apiFailedCount > 0 && manualReadyCount == 0 {
		finalStatus = "failed"
	}

	varBytes, _ := json.Marshal(variants)
	resBytes, _ := json.Marshal(results)
	updated, err := s.store.UpdateSocialPost(ctx, post.ID, finalStatus, peerStatus, peerNotes, string(varBytes), string(resBytes), publishedAt)
	return updated, results, err
}

func (s *Service) publishToPlatformAPI(
	ctx context.Context,
	site db.SiteRecord,
	ch db.SocialChannelRecord,
	title, content, linkURL, imageURL, nowStr string,
) ChannelPublishResult {
	if ch.PublishMode != "official_api" {
		if ch.Platform == "google_business_profile" && s.google != nil {
			// Still allow GBP if OAuth + approved location exist and user switches mode to official_api.
			return ChannelPublishResult{
				Platform: ch.Platform, Status: "ready_to_post", Mode: "manual_copy",
				ExternalPostURL: ch.ProfileURL,
				Message:         "Ready for 1-click copy. Switch channel mode to Official API once GBP API access (or Meta/LinkedIn/X token) is ready.",
				UpdatedAt:       nowStr,
			}
		}
		return ChannelPublishResult{
			Platform: ch.Platform, Status: "ready_to_post", Mode: "manual_copy",
			ExternalPostURL: ch.ProfileURL,
			Message:         "Copy prepared for manual publishing. Add an official API token in Channel Settings to post automatically.",
			UpdatedAt:       nowStr,
		}
	}

	switch ch.Platform {
	case "google_business_profile":
		tok, err := s.resolveGBPToken(ctx, site.ID, ch)
		if err != nil {
			return ChannelPublishResult{
				Platform: ch.Platform, Status: "ready_to_post", Mode: "manual_copy", ExternalPostURL: ch.ProfileURL,
				Message: "GBP API unavailable (" + err.Error() + "). Copy update and post manually in Google Business Profile.", UpdatedAt: nowStr,
			}
		}
		locID := strings.TrimSpace(ch.TargetIdentifier)
		if locID == "" {
			if locs, lErr := s.store.ListGBPLocations(ctx, site.ID); lErr == nil {
				for _, l := range locs {
					if l.APIAccessStatus == "approved" && l.LocationResourceID != "" && l.LocationResourceID != "pending" {
						locID = l.LocationResourceID
						break
					}
				}
			}
		}
		if locID == "" {
			return ChannelPublishResult{
				Platform: ch.Platform, Status: "ready_to_post", Mode: "manual_copy", ExternalPostURL: ch.ProfileURL,
				Message: "No verified GBP Location resource ID available yet (awaiting Google Basic API approval). Copy and post in GBP directly.", UpdatedAt: nowStr,
			}
		}
		payload := map[string]any{
			"languageCode": "en",
			"summary":      trimRunes(content, 1500),
			"topicType":    "STANDARD",
		}
		if strings.HasPrefix(linkURL, "https://") || strings.HasPrefix(linkURL, "http://") {
			payload["callToAction"] = map[string]string{"actionType": "LEARN_MORE", "url": linkURL}
		}
		endpoint := s.endpoints.GBPPostBase + "/" + strings.TrimLeft(locID, "/") + "/localPosts"
		var respObj struct {
			Name      string `json:"name"`
			SearchURL string `json:"searchUrl"`
		}
		if err := s.doBearerJSON(ctx, http.MethodPost, endpoint, tok, nil, payload, &respObj); err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "failed", Mode: "official_api", Message: err.Error(), UpdatedAt: nowStr}
		}
		return ChannelPublishResult{
			Platform: ch.Platform, Status: "published", Mode: "official_api",
			ExternalPostID: respObj.Name, ExternalPostURL: firstNonEmpty(respObj.SearchURL, ch.ProfileURL),
			Message: "Published Google Business Profile update.", UpdatedAt: nowStr,
		}

	case "linkedin":
		tok, err := s.decryptToken(ch.ConfigEncrypted)
		if err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "setup_required", Mode: "official_api", Message: "LinkedIn token missing: " + err.Error(), UpdatedAt: nowStr}
		}
		author := strings.TrimSpace(ch.TargetIdentifier)
		if author == "" {
			return ChannelPublishResult{Platform: ch.Platform, Status: "setup_required", Mode: "official_api", Message: "Set LinkedIn Author URN (e.g. urn:li:organization:12345) in channel settings.", UpdatedAt: nowStr}
		}
		shareContent := map[string]any{
			"shareCommentary":    map[string]string{"text": trimRunes(content, 2900)},
			"shareMediaCategory": "NONE",
		}
		if isPublicHTTPURL(linkURL) {
			shareContent["shareMediaCategory"] = "ARTICLE"
			shareContent["media"] = []map[string]any{{
				"status":      "READY",
				"originalUrl": linkURL,
				"title":       map[string]string{"text": trimRunes(title, 180)},
			}}
		}
		payload := map[string]any{
			"author":         author,
			"lifecycleState": "PUBLISHED",
			"specificContent": map[string]any{
				"com.linkedin.ugc.ShareContent": shareContent,
			},
			"visibility": map[string]string{"com.linkedin.ugc.MemberNetworkVisibility": "PUBLIC"},
		}
		var respObj struct {
			ID string `json:"id"`
		}
		headers := map[string]string{"X-Restli-Protocol-Version": "2.0.0"}
		if err := s.doBearerJSON(ctx, http.MethodPost, s.endpoints.LinkedInBase+"/v2/ugcPosts", tok, headers, payload, &respObj); err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "failed", Mode: "official_api", Message: err.Error(), UpdatedAt: nowStr}
		}
		return ChannelPublishResult{
			Platform: ch.Platform, Status: "published", Mode: "official_api",
			ExternalPostID: respObj.ID, ExternalPostURL: ch.ProfileURL,
			Message: "Published to LinkedIn via official ugcPosts API.", UpdatedAt: nowStr,
		}

	case "facebook":
		tok, err := s.decryptToken(ch.ConfigEncrypted)
		if err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "setup_required", Mode: "official_api", Message: "Facebook Page token missing: " + err.Error(), UpdatedAt: nowStr}
		}
		pageID := strings.TrimSpace(ch.TargetIdentifier)
		if pageID == "" {
			return ChannelPublishResult{Platform: ch.Platform, Status: "setup_required", Mode: "official_api", Message: "Set Facebook Page ID in channel settings.", UpdatedAt: nowStr}
		}
		payload := map[string]any{"message": content}
		if isPublicHTTPURL(linkURL) {
			payload["link"] = linkURL
		}
		var respObj struct {
			ID string `json:"id"`
		}
		endpoint := s.endpoints.MetaGraphBase + "/" + url.PathEscape(pageID) + "/feed"
		if err := s.doBearerJSON(ctx, http.MethodPost, endpoint, tok, nil, payload, &respObj); err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "failed", Mode: "official_api", Message: err.Error(), UpdatedAt: nowStr}
		}
		return ChannelPublishResult{
			Platform: ch.Platform, Status: "published", Mode: "official_api",
			ExternalPostID: respObj.ID, ExternalPostURL: ch.ProfileURL,
			Message: "Published to Facebook Page via Meta Graph API.", UpdatedAt: nowStr,
		}

	case "instagram":
		tok, err := s.decryptToken(ch.ConfigEncrypted)
		if err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "setup_required", Mode: "official_api", Message: "Instagram Graph token missing: " + err.Error(), UpdatedAt: nowStr}
		}
		igID := strings.TrimSpace(ch.TargetIdentifier)
		if igID == "" {
			return ChannelPublishResult{Platform: ch.Platform, Status: "setup_required", Mode: "official_api", Message: "Set Instagram Business User ID in channel settings.", UpdatedAt: nowStr}
		}
		if !isPublicHTTPURL(imageURL) {
			return ChannelPublishResult{
				Platform: ch.Platform, Status: "ready_to_post", Mode: "manual_copy", ExternalPostURL: ch.ProfileURL,
				Message: "Instagram Graph API requires a public https:// image URL. Add an image URL or copy caption to post via Instagram app.", UpdatedAt: nowStr,
			}
		}
		var mediaResp struct {
			ID string `json:"id"`
		}
		createEndpoint := s.endpoints.MetaGraphBase + "/" + url.PathEscape(igID) + "/media"
		if err := s.doBearerJSON(ctx, http.MethodPost, createEndpoint, tok, nil, map[string]any{
			"image_url": imageURL,
			"caption":   trimRunes(content, 2100),
		}, &mediaResp); err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "failed", Mode: "official_api", Message: err.Error(), UpdatedAt: nowStr}
		}
		var pubResp struct {
			ID string `json:"id"`
		}
		pubEndpoint := s.endpoints.MetaGraphBase + "/" + url.PathEscape(igID) + "/media_publish"
		if err := s.doBearerJSON(ctx, http.MethodPost, pubEndpoint, tok, nil, map[string]any{"creation_id": mediaResp.ID}, &pubResp); err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "failed", Mode: "official_api", Message: err.Error(), UpdatedAt: nowStr}
		}
		return ChannelPublishResult{
			Platform: ch.Platform, Status: "published", Mode: "official_api",
			ExternalPostID: pubResp.ID, ExternalPostURL: ch.ProfileURL,
			Message: "Published to Instagram Business via Meta Graph API.", UpdatedAt: nowStr,
		}

	case "x":
		tok, err := s.decryptToken(ch.ConfigEncrypted)
		if err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "setup_required", Mode: "official_api", Message: "X API OAuth 2.0 user token missing: " + err.Error(), UpdatedAt: nowStr}
		}
		tweetText := trimRunes(content, 280)
		var respObj struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := s.doBearerJSON(ctx, http.MethodPost, s.endpoints.XBase+"/2/tweets", tok, nil, map[string]any{"text": tweetText}, &respObj); err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "failed", Mode: "official_api", Message: err.Error(), UpdatedAt: nowStr}
		}
		postURL := ch.ProfileURL
		if respObj.Data.ID != "" {
			postURL = "https://x.com/i/web/status/" + respObj.Data.ID
		}
		return ChannelPublishResult{
			Platform: ch.Platform, Status: "published", Mode: "official_api",
			ExternalPostID: respObj.Data.ID, ExternalPostURL: postURL,
			Message: "Published post on X.", UpdatedAt: nowStr,
		}

	case "github":
		tok, err := s.decryptToken(ch.ConfigEncrypted)
		if err != nil {
			if strings.TrimSpace(s.cfg.GitHubToken) != "" {
				tok = strings.TrimSpace(s.cfg.GitHubToken)
			} else {
				return ChannelPublishResult{
					Platform: ch.Platform, Status: "ready_to_post", Mode: "manual_copy", ExternalPostURL: ch.ProfileURL,
					Message: "No Gist-enabled token saved for GitHub announcement. Copy text or add a GitHub token with gist scope.", UpdatedAt: nowStr,
				}
			}
		}
		var gistResp struct {
			ID      string `json:"id"`
			HTMLURL string `json:"html_url"`
		}
		body := fmt.Sprintf("# %s\n\n%s\n", title, content)
		if linkURL != "" {
			body += "\nLearn more: " + linkURL + "\n"
		}
		if err := s.doBearerJSON(ctx, http.MethodPost, s.endpoints.GitHubBase+"/gists", tok, map[string]string{
			"Accept":               "application/vnd.github+json",
			"X-GitHub-Api-Version": "2022-11-28",
		}, map[string]any{
			"description": title,
			"public":      true,
			"files": map[string]any{
				"macwell-update.md": map[string]string{"content": body},
			},
		}, &gistResp); err != nil {
			return ChannelPublishResult{Platform: ch.Platform, Status: "failed", Mode: "official_api", Message: err.Error(), UpdatedAt: nowStr}
		}
		return ChannelPublishResult{
			Platform: ch.Platform, Status: "published", Mode: "official_api",
			ExternalPostID: gistResp.ID, ExternalPostURL: gistResp.HTMLURL,
			Message: "Published public GitHub engineering note.", UpdatedAt: nowStr,
		}

	default:
		return ChannelPublishResult{
			Platform: ch.Platform, Status: "ready_to_post", Mode: "manual_copy", ExternalPostURL: ch.ProfileURL,
			Message: "Copy prepared for publishing on this channel.", UpdatedAt: nowStr,
		}
	}
}

func (s *Service) resolveGBPToken(ctx context.Context, siteID uint64, ch db.SocialChannelRecord) (string, error) {
	if s.google != nil {
		if tok, err := s.google.GetGBPAccessToken(ctx, siteID); err == nil && strings.TrimSpace(tok) != "" {
			return tok, nil
		}
	}
	return s.decryptToken(ch.ConfigEncrypted)
}

func (s *Service) doBearerJSON(ctx context.Context, method, endpoint, token string, extraHeaders map[string]string, bodyObj any, out any) error {
	raw, err := json.Marshal(bodyObj)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Macwell-SEO-Platform/1.0")
	req.Header.Set("Authorization", "Bearer "+token)
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := s.httpClient.Do(req) // #nosec G107 -- requests pinned strictly to official platform API endpoints
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxSocialResponseBytes))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(respBytes))
		if len(msg) > 220 {
			msg = msg[:220]
		}
		return fmt.Errorf("platform API status %d: %s", resp.StatusCode, msg)
	}
	if out != nil && len(respBytes) > 0 {
		_ = json.Unmarshal(respBytes, out)
	}
	return nil
}

func deterministicVariants(site db.SiteRecord, title, baseContent, linkURL string, platforms []string) map[string]string {
	out := make(map[string]string, len(platforms))
	for _, p := range platforms {
		k := strings.ToLower(strings.TrimSpace(p))
		if k != "" {
			out[k] = formatSingleVariant(k, title, baseContent, linkURL)
		}
	}
	return out
}

func formatSingleVariant(platform, title, baseContent, linkURL string) string {
	core := strings.TrimSpace(baseContent)
	if core == "" {
		core = strings.TrimSpace(title)
	}
	linkLine := ""
	if strings.TrimSpace(linkURL) != "" {
		linkLine = "\n\nLearn more: " + strings.TrimSpace(linkURL)
	}
	switch platform {
	case "google_business_profile":
		return fmt.Sprintf("%s\n\n%s\n\nMacwell Technologies — Amreli, Gujarat, India.%s", title, core, linkLine)
	case "instagram":
		return fmt.Sprintf("%s\n\n%s%s\n\n#MacwellTechnologies #SoftwareDevelopment #Amreli #Gujarat #WebDevelopment #SaaS", title, core, linkLine)
	case "facebook":
		return fmt.Sprintf("%s\n\n%s%s", title, core, linkLine)
	case "linkedin":
		return fmt.Sprintf("%s\n\n%s%s\n\n#SoftwareEngineering #CustomSoftware #SaaS #WebApps #Gujarat", title, core, linkLine)
	case "x":
		if strings.TrimSpace(linkURL) != "" {
			maxCore := 275 - len([]rune(strings.TrimSpace(linkURL))) - 1
			if maxCore < 40 {
				maxCore = 40
			}
			return trimRunes(core, maxCore) + " " + strings.TrimSpace(linkURL)
		}
		return trimRunes(title+" — "+core, 280)
	case "github":
		return fmt.Sprintf("### %s\n\n%s%s", title, core, linkLine)
	case "clutch":
		return fmt.Sprintf("%s\n\n%s\n\nService focus: Custom Software, Web/Mobile Apps, CRM & SaaS Engineering (Amreli, Gujarat, India).%s", title, core, linkLine)
	default:
		return fmt.Sprintf("%s\n\n%s%s", title, core, linkLine)
	}
}

func parseStringSlice(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func parseStringMap(raw string) map[string]string {
	out := map[string]string{}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func parseResultMap(raw string) map[string]ChannelPublishResult {
	out := map[string]ChannelPublishResult{}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func isPublicHTTPURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

func trimRunes(s string, maxLen int) string {
	rs := []rune(strings.TrimSpace(s))
	if len(rs) <= maxLen {
		return string(rs)
	}
	if maxLen <= 3 {
		return string(rs[:maxLen])
	}
	return strings.TrimSpace(string(rs[:maxLen-1])) + "…"
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
