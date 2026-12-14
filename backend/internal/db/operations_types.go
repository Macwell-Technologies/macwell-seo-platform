package db

import "time"

// ContentBriefRecord represents a row in content_briefs.
type ContentBriefRecord struct {
	ID                 uint64    `json:"id"`
	SiteID             uint64    `json:"site_id"`
	ServicePillarID    *uint64   `json:"service_pillar_id,omitempty"`
	ServicePillarName  string    `json:"service_pillar_name,omitempty"`
	Title              string    `json:"title"`
	TargetSlug         string    `json:"target_slug"`
	SearchIntent       string    `json:"search_intent"`
	PrimaryKeyword     string    `json:"primary_keyword"`
	OutlineJSON        string    `json:"outline_json,omitempty"`
	FAQSuggestionsJSON string    `json:"faq_suggestions_json,omitempty"`
	GeneratedBy        string    `json:"generated_by"`
	Status             string    `json:"status"`
	CreatedBy          *uint64   `json:"created_by,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// ContentBriefInput defines creation parameters for content_briefs.
type ContentBriefInput struct {
	SiteID             uint64
	ServicePillarID    *uint64
	Title              string
	TargetSlug         string
	SearchIntent       string
	PrimaryKeyword     string
	OutlineJSON        string
	FAQSuggestionsJSON string
	GeneratedBy        string
	Status             string
	CreatedBy          *uint64
}

// ContentCalendarItemRecord represents a row in content_calendar_items.
type ContentCalendarItemRecord struct {
	ID             uint64     `json:"id"`
	SiteID         uint64     `json:"site_id"`
	BriefID        *uint64    `json:"brief_id,omitempty"`
	Title          string     `json:"title"`
	TargetURL      string     `json:"target_url"`
	ScheduledDate  *time.Time `json:"scheduled_date,omitempty"`
	Status         string     `json:"status"`
	AssignedUserID *uint64    `json:"assigned_user_id,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// ContentCalendarItemInput defines creation parameters for content_calendar_items.
type ContentCalendarItemInput struct {
	SiteID         uint64
	BriefID        *uint64
	Title          string
	TargetURL      string
	ScheduledDate  *time.Time
	Status         string
	AssignedUserID *uint64
}

// InternalLinkSuggestionRecord represents a row in internal_link_suggestions.
type InternalLinkSuggestionRecord struct {
	ID              uint64    `json:"id"`
	SiteID          uint64    `json:"site_id"`
	SourceURL       string    `json:"source_url"`
	TargetURL       string    `json:"target_url"`
	SuggestedAnchor string    `json:"suggested_anchor"`
	RelevanceScore  float64   `json:"relevance_score"`
	Rationale       string    `json:"rationale"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
}

// InternalLinkSuggestionInput defines persistence fields for internal link recommendations.
type InternalLinkSuggestionInput struct {
	SourceURL       string
	TargetURL       string
	SuggestedAnchor string
	RelevanceScore  float64
	Rationale       string
}

// BacklinkOpportunityRecord represents a row in backlink_opportunities.
type BacklinkOpportunityRecord struct {
	ID             uint64    `json:"id"`
	SiteID         uint64    `json:"site_id"`
	Domain         string    `json:"domain"`
	OpportunityURL string    `json:"opportunity_url"`
	Category       string    `json:"category"`
	ContactEmail   string    `json:"contact_email"`
	OutreachStatus string    `json:"outreach_status"`
	DraftSubject   string    `json:"draft_subject"`
	DraftBody      string    `json:"draft_body"`
	Notes          string    `json:"notes"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// BacklinkOpportunityInput defines insertion parameters for backlink_opportunities.
type BacklinkOpportunityInput struct {
	SiteID         uint64
	Domain         string
	OpportunityURL string
	Category       string
	ContactEmail   string
	OutreachStatus string
	DraftSubject   string
	DraftBody      string
	Notes          string
}

// BacklinkRecord represents a row in backlink_records.
type BacklinkRecord struct {
	ID             uint64     `json:"id"`
	SiteID         uint64     `json:"site_id"`
	SourceURL      string     `json:"source_url"`
	TargetURL      string     `json:"target_url"`
	AnchorText     string     `json:"anchor_text"`
	DataSource     string     `json:"data_source"`
	IsActive       bool       `json:"is_active"`
	LastVerifiedAt *time.Time `json:"last_verified_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// SEOReportRecord represents a row in seo_reports.
type SEOReportRecord struct {
	ID          uint64    `json:"id"`
	SiteID      uint64    `json:"site_id"`
	PeriodType  string    `json:"period_type"`
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	ReportJSON  string    `json:"report_json"`
	CreatedAt   time.Time `json:"created_at"`
}

// SEOReportInput defines creation parameters for seo_reports.
type SEOReportInput struct {
	SiteID      uint64
	PeriodType  string
	PeriodStart time.Time
	PeriodEnd   time.Time
	ReportJSON  string
}
