package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/social"
)

type upsertSocialChannelRequest struct {
	SiteID           uint64 `json:"site_id" validate:"required,min=1"`
	DisplayName      string `json:"display_name" validate:"max=128"`
	ProfileURL       string `json:"profile_url" validate:"max=512"`
	Handle           string `json:"handle" validate:"max=128"`
	PublishMode      string `json:"publish_mode" validate:"required,oneof=official_api manual_copy"`
	TargetIdentifier string `json:"target_identifier" validate:"max=255"`
	APIToken         string `json:"api_token" validate:"max=2048"`
	ClearToken       bool   `json:"clear_token"`
	IsEnabled        bool   `json:"is_enabled"`
}

type createSocialChannelRequest struct {
	SiteID           uint64 `json:"site_id" validate:"required,min=1"`
	Platform         string `json:"platform" validate:"required,min=2,max=64"`
	DisplayName      string `json:"display_name" validate:"required,min=2,max=128"`
	ProfileURL       string `json:"profile_url" validate:"max=512"`
	Handle           string `json:"handle" validate:"max=128"`
	PublishMode      string `json:"publish_mode" validate:"omitempty,oneof=official_api manual_copy"`
	TargetIdentifier string `json:"target_identifier" validate:"max=255"`
	APIToken         string `json:"api_token" validate:"max=2048"`
	IsEnabled        bool   `json:"is_enabled"`
}

type adaptSocialPostRequest struct {
	SiteID      uint64   `json:"site_id" validate:"required,min=1"`
	Title       string   `json:"title" validate:"required,min=3,max=255"`
	BaseContent string   `json:"base_content" validate:"required,min=5,max=5000"`
	LinkURL     string   `json:"link_url" validate:"max=512"`
	Platforms   []string `json:"platforms"`
}

type createSocialPostRequest struct {
	SiteID           uint64            `json:"site_id" validate:"required,min=1"`
	Title            string            `json:"title" validate:"required,min=3,max=255"`
	BaseContent      string            `json:"base_content" validate:"required,min=5,max=5000"`
	LinkURL          string            `json:"link_url" validate:"max=512"`
	ImageURL         string            `json:"image_url" validate:"max=512"`
	TargetPlatforms  []string          `json:"target_platforms" validate:"required,min=1"`
	PlatformVariants map[string]string `json:"platform_variants"`
	PublishNow       bool              `json:"publish_now"`
}

type publishSocialPostRequest struct {
	Platforms []string `json:"platforms"`
}

type markSocialPublishedRequest struct {
	Platform        string `json:"platform" validate:"required,min=1,max=64"`
	ExternalPostURL string `json:"external_post_url" validate:"max=512"`
}

func (s *Server) socialService() *social.Service {
	var llmClient *llm.Client
	if s.agent != nil {
		llmClient = s.agent.LLM
	}
	return social.NewService(s.cfg, s.store, llmClient, s.google, s.log)
}

func (s *Server) handleListSocialChannels(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"channels": []any{}})
		return
	}
	channels, err := s.store.ListSocialChannels(r.Context(), siteID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load social publishing channels")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "channels": channels})
}

func (s *Server) handleUpsertSocialChannel(w http.ResponseWriter, r *http.Request) {
	platform := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "platform")))
	if platform == "" {
		writeError(w, r, http.StatusBadRequest, "invalid_platform", "Platform identifier is required")
		return
	}
	var req upsertSocialChannelRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	var encPtr *string
	if req.ClearToken {
		empty := ""
		encPtr = &empty
	} else if strings.TrimSpace(req.APIToken) != "" {
		enc, err := s.socialService().EncryptToken(req.APIToken)
		if err != nil {
			writeError(w, r, http.StatusInternalServerError, "encryption_error", "Failed to encrypt API token")
			return
		}
		encPtr = &enc
	}
	ch, err := s.store.UpsertSocialChannel(r.Context(), db.SocialChannelInput{
		SiteID:           req.SiteID,
		Platform:         platform,
		DisplayName:      req.DisplayName,
		ProfileURL:       req.ProfileURL,
		Handle:           req.Handle,
		PublishMode:      req.PublishMode,
		TargetIdentifier: req.TargetIdentifier,
		ConfigEncrypted:  encPtr,
		IsEnabled:        req.IsEnabled,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to save channel settings")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "social.channel.update", "social_channel", ch.Platform, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"channel": ch})
}

func (s *Server) handleCreateSocialChannel(w http.ResponseWriter, r *http.Request) {
	var req createSocialChannelRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	plat := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(req.Platform), " ", "_"))
	mode := req.PublishMode
	if mode == "" {
		mode = "manual_copy"
	}
	var encPtr *string
	if strings.TrimSpace(req.APIToken) != "" {
		enc, err := s.socialService().EncryptToken(req.APIToken)
		if err != nil {
			writeError(w, r, http.StatusInternalServerError, "encryption_error", "Failed to encrypt API token")
			return
		}
		encPtr = &enc
	}
	ch, err := s.store.UpsertSocialChannel(r.Context(), db.SocialChannelInput{
		SiteID:           req.SiteID,
		Platform:         plat,
		DisplayName:      req.DisplayName,
		ProfileURL:       req.ProfileURL,
		Handle:           req.Handle,
		PublishMode:      mode,
		TargetIdentifier: req.TargetIdentifier,
		ConfigEncrypted:  encPtr,
		IsEnabled:        true,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to create social channel")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &req.SiteID, "social.channel.create", "social_channel", ch.Platform, clientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"channel": ch})
}

func (s *Server) handleListSocialPosts(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"posts": []any{}})
		return
	}
	posts, err := s.store.ListSocialPosts(r.Context(), siteID, 40)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load social posts")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "posts": posts})
}

func (s *Server) handleAdaptSocialPost(w http.ResponseWriter, r *http.Request) {
	var req adaptSocialPostRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}
	variants, modelUsed, err := s.socialService().AdaptVariants(r.Context(), site, req.Title, req.BaseContent, req.LinkURL, req.Platforms)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "adapt_failed", "Failed to adapt post variants")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"variants": variants, "model_used": modelUsed})
}

func (s *Server) handleCreateSocialPost(w http.ResponseWriter, r *http.Request) {
	var req createSocialPostRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	targetsJSON, _ := json.Marshal(req.TargetPlatforms)
	variants := req.PlatformVariants
	if len(variants) == 0 {
		variants, _, _ = s.socialService().AdaptVariants(r.Context(), site, req.Title, req.BaseContent, req.LinkURL, req.TargetPlatforms)
	}
	variantsJSON, _ := json.Marshal(variants)

	post, err := s.store.CreateSocialPost(r.Context(), db.SocialPostInput{
		SiteID:               site.ID,
		Title:                req.Title,
		BaseContent:          req.BaseContent,
		LinkURL:              req.LinkURL,
		ImageURL:             req.ImageURL,
		TargetPlatformsJSON:  string(targetsJSON),
		PlatformVariantsJSON: string(variantsJSON),
		Status:               "draft",
		CreatedBy:            &user.ID,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to save post")
		return
	}

	var results map[string]social.ChannelPublishResult
	if req.PublishNow {
		post, results, err = s.socialService().PublishPost(r.Context(), site, post, req.TargetPlatforms)
		if err != nil {
			_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "social.post.blocked", "social_post", strconv.FormatUint(post.ID, 10), clientIP(r), "")
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "post": post})
			return
		}
	}
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "social.post.create", "social_post", strconv.FormatUint(post.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"post": post, "results": results})
}

func (s *Server) handlePublishSocialPost(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Post ID must be a positive integer")
		return
	}
	post, err := s.store.GetSocialPost(r.Context(), id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "not_found", "Social post not found")
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), post.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}
	var req publishSocialPostRequest
	_, _ = decodeAndValidate(r, &req)

	updated, results, err := s.socialService().PublishPost(r.Context(), site, post, req.Platforms)
	if err != nil {
		writeError(w, r, http.StatusUnprocessableEntity, "publish_failed", err.Error())
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "social.post.publish", "social_post", strconv.FormatUint(id, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"post": updated, "results": results})
}

func (s *Server) handleMarkSocialPostPublished(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Post ID must be a positive integer")
		return
	}
	var req markSocialPublishedRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	post, err := s.store.GetSocialPost(r.Context(), id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "not_found", "Social post not found")
		return
	}
	plat := strings.ToLower(strings.TrimSpace(req.Platform))
	results := map[string]social.ChannelPublishResult{}
	if strings.TrimSpace(post.PublishResultsJSON) != "" {
		_ = json.Unmarshal([]byte(post.PublishResultsJSON), &results)
	}
	now := time.Now().UTC()
	results[plat] = social.ChannelPublishResult{
		Platform:        plat,
		Status:          "published",
		Mode:            "manual_copy",
		ExternalPostURL: strings.TrimSpace(req.ExternalPostURL),
		Message:         "Marked published manually by operator.",
		UpdatedAt:       now.Format(time.RFC3339),
	}

	var targets []string
	_ = json.Unmarshal([]byte(post.TargetPlatformsJSON), &targets)
	allDone := len(targets) > 0
	for _, t := range targets {
		if results[strings.ToLower(strings.TrimSpace(t))].Status != "published" {
			allDone = false
			break
		}
	}
	status := "partially_published"
	if allDone {
		status = "published"
	}
	resBytes, _ := json.Marshal(results)
	updated, err := s.store.UpdateSocialPost(r.Context(), id, status, post.PeerReviewStatus, post.PeerReviewNotes, "", string(resBytes), &now)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update post status")
		return
	}
	_ = s.store.UpdateSocialChannelPublishState(r.Context(), post.SiteID, plat, "published", "", &now)
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &post.SiteID, "social.post.mark_published", "social_post", strconv.FormatUint(id, 10), clientIP(r), plat)
	writeJSON(w, http.StatusOK, map[string]any{"post": updated})
}
