package db

import "time"

// SocialChannelInput creates or updates a social/directory distribution channel.
type SocialChannelInput struct {
	SiteID           uint64
	Platform         string
	DisplayName      string
	ProfileURL       string
	Handle           string
	PublishMode      string
	TargetIdentifier string
	ConfigEncrypted  *string // nil keeps existing encrypted token untouched; pointer sets/clears it
	HasAPIToken      *bool
	IsEnabled        bool
}

// SocialChannelRecord mirrors social_channels without ever exposing raw tokens in JSON.
type SocialChannelRecord struct {
	ID               uint64     `json:"id"`
	SiteID           uint64     `json:"site_id"`
	Platform         string     `json:"platform"`
	DisplayName      string     `json:"display_name"`
	ProfileURL       string     `json:"profile_url"`
	Handle           string     `json:"handle"`
	PublishMode      string     `json:"publish_mode"`
	TargetIdentifier string     `json:"target_identifier"`
	ConfigEncrypted  string     `json:"-"`
	HasAPIToken      bool       `json:"has_api_token"`
	IsEnabled        bool       `json:"is_enabled"`
	LastStatus       string     `json:"last_status,omitempty"`
	LastError        string     `json:"last_error,omitempty"`
	LastPublishedAt  *time.Time `json:"last_published_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// SocialPostInput inserts a multi-platform announcement or post draft.
type SocialPostInput struct {
	SiteID               uint64
	Title                string
	BaseContent          string
	LinkURL              string
	ImageURL             string
	TargetPlatformsJSON  string
	PlatformVariantsJSON string
	PeerReviewStatus     string
	PeerReviewNotes      string
	PublishResultsJSON   string
	Status               string
	CreatedBy            *uint64
}

// SocialPostRecord mirrors social_posts.
type SocialPostRecord struct {
	ID                   uint64     `json:"id"`
	SiteID               uint64     `json:"site_id"`
	Title                string     `json:"title"`
	BaseContent          string     `json:"base_content"`
	LinkURL              string     `json:"link_url,omitempty"`
	ImageURL             string     `json:"image_url,omitempty"`
	TargetPlatformsJSON  string     `json:"target_platforms_json,omitempty"`
	PlatformVariantsJSON string     `json:"platform_variants_json,omitempty"`
	PeerReviewStatus     string     `json:"peer_review_status,omitempty"`
	PeerReviewNotes      string     `json:"peer_review_notes,omitempty"`
	PublishResultsJSON   string     `json:"publish_results_json,omitempty"`
	Status               string     `json:"status"`
	CreatedBy            *uint64    `json:"created_by,omitempty"`
	PublishedAt          *time.Time `json:"published_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}
