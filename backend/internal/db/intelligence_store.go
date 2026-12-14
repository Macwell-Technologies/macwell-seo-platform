package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
)

// ServicePillarRecord mirrors a row in service_pillars.
type ServicePillarRecord struct {
	ID         uint64 `json:"id"`
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	TargetPath string `json:"target_path"`
	IsCore     bool   `json:"is_core"`
}

// GSCQueryPageStat holds aggregated real Search Console telemetry per query + landing page.
type GSCQueryPageStat struct {
	QueryText   string
	PageURL     string
	Clicks      uint64
	Impressions uint64
	CTR         float64
	AvgPosition float64
}

// TrackedKeywordInput syncs a discovered query into the core keywords table.
type TrackedKeywordInput struct {
	ServicePillarID *uint64
	KeywordText     string
	SearchIntent    string
	GeoRelevance    string
	Source          string
	IsEstimated     bool
	CurrentPosition float64
	Impressions30d  uint32
	Clicks30d       uint32
	TargetURL       string
	PriorityScore   uint16
}

// KeywordOpportunityInput persists a scored keyword opportunity.
type KeywordOpportunityInput struct {
	ServicePillarID      *uint64
	QueryText            string
	AssociatedPageURL    string
	SearchIntent         string
	Clicks               uint64
	Impressions          uint64
	CTR                  float64
	AvgPosition          float64
	PrevClicks           uint64
	PrevImpressions      uint64
	PrevAvgPosition      float64
	ImpressionsChangePct float64
	ClicksChange         int64
	PositionDelta        float64
	OpportunityType      string
	OpportunityScore     float64
	ScoreBreakdownJSON   string
	Confidence           float64
	EstimatedEffort      string
	IsEstimate           bool
	RecommendedAction    string
	Evidence             string
}

// KeywordOpportunityRecord mirrors a row in keyword_opportunities.
type KeywordOpportunityRecord struct {
	ID                   uint64    `json:"id"`
	SiteID               uint64    `json:"site_id"`
	ServicePillarID      *uint64   `json:"service_pillar_id,omitempty"`
	ServicePillarName    string    `json:"service_pillar_name,omitempty"`
	QueryText            string    `json:"query_text"`
	AssociatedPageURL    string    `json:"associated_page_url"`
	SearchIntent         string    `json:"search_intent"`
	Clicks               uint64    `json:"clicks"`
	Impressions          uint64    `json:"impressions"`
	CTR                  float64   `json:"ctr"`
	AvgPosition          float64   `json:"avg_position"`
	PrevClicks           uint64    `json:"prev_clicks"`
	PrevImpressions      uint64    `json:"prev_impressions"`
	PrevAvgPosition      float64   `json:"prev_avg_position"`
	ImpressionsChangePct float64   `json:"impressions_change_pct"`
	ClicksChange         int64     `json:"clicks_change"`
	PositionDelta        float64   `json:"position_delta"`
	OpportunityType      string    `json:"opportunity_type"`
	OpportunityScore     float64   `json:"opportunity_score"`
	ScoreBreakdownJSON   string    `json:"score_breakdown_json,omitempty"`
	Confidence           float64   `json:"confidence"`
	EstimatedEffort      string    `json:"estimated_effort"`
	IsEstimate           bool      `json:"is_estimate"`
	RecommendedAction    string    `json:"recommended_action"`
	Evidence             string    `json:"evidence"`
	Status               string    `json:"status"`
	DetectedAt           time.Time `json:"detected_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// KeywordOppFilter filters keyword_opportunities queries.
type KeywordOppFilter struct {
	SiteID          uint64
	ServicePillarID uint64
	OpportunityType string
	SearchIntent    string
	Status          string
	QuerySearch     string
	Limit           int
	Offset          int
}

// KeywordPageAssociationInput persists a query -> page performance & relevance mapping.
type KeywordPageAssociationInput struct {
	QueryText       string
	PageURL         string
	Clicks          uint64
	Impressions     uint64
	CTR             float64
	AvgPosition     float64
	InTitle         bool
	InH1            bool
	IsPrimaryTarget bool
	ImpressionShare float64
}

// KeywordPageAssociationRecord mirrors keyword_page_associations.
type KeywordPageAssociationRecord struct {
	ID              uint64    `json:"id"`
	SiteID          uint64    `json:"site_id"`
	QueryText       string    `json:"query_text"`
	PageURL         string    `json:"page_url"`
	Clicks          uint64    `json:"clicks"`
	Impressions     uint64    `json:"impressions"`
	CTR             float64   `json:"ctr"`
	AvgPosition     float64   `json:"avg_position"`
	InTitle         bool      `json:"in_title"`
	InH1            bool      `json:"in_h1"`
	IsPrimaryTarget bool      `json:"is_primary_target"`
	ImpressionShare float64   `json:"impression_share"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// PageSpeedAuditRecord stores PSI v5 audits with strict Lab vs CrUX Field separation.
type PageSpeedAuditRecord struct {
	ID                 uint64    `json:"id"`
	SiteID             uint64    `json:"site_id"`
	PageURL            string    `json:"page_url"`
	Strategy           string    `json:"strategy"`
	Status             string    `json:"status"`
	DataSource         string    `json:"data_source"`
	PerformanceScore   *uint16   `json:"performance_score,omitempty"`
	AccessibilityScore *uint16   `json:"accessibility_score,omitempty"`
	BestPracticesScore *uint16   `json:"best_practices_score,omitempty"`
	SEOScore           *uint16   `json:"seo_score,omitempty"`
	LabLCPMS           *uint32   `json:"lab_lcp_ms,omitempty"`
	LabCLS             *float64  `json:"lab_cls,omitempty"`
	LabFCPMS           *uint32   `json:"lab_fcp_ms,omitempty"`
	LabSpeedIndexMS    *uint32   `json:"lab_speed_index_ms,omitempty"`
	LabTBTMS           *uint32   `json:"lab_tbt_ms,omitempty"`
	LabTTFBMS          *uint32   `json:"lab_ttfb_ms,omitempty"`
	FieldAvailable     bool      `json:"field_available"`
	FieldCategory      string    `json:"field_category,omitempty"`
	FieldLCPMS         *uint32   `json:"field_lcp_ms,omitempty"`
	FieldINPMS         *uint32   `json:"field_inp_ms,omitempty"`
	FieldCLS           *float64  `json:"field_cls,omitempty"`
	FieldFCPMS         *uint32   `json:"field_fcp_ms,omitempty"`
	FieldTTFBMS        *uint32   `json:"field_ttfb_ms,omitempty"`
	OpportunitiesJSON  string    `json:"opportunities_json,omitempty"`
	DiagnosticsJSON    string    `json:"diagnostics_json,omitempty"`
	ErrorMessage       string    `json:"error_message,omitempty"`
	AuditedAt          time.Time `json:"audited_at"`
}

// SEOOpportunityInput stores a unified prioritized intelligence opportunity.
type SEOOpportunityInput struct {
	OpportunityKey      string
	Category            string
	Title               string
	Description         string
	Evidence            string
	AffectedPagesJSON   string
	ExpectedBenefit     string
	Confidence          float64
	PriorityLevel       string
	PriorityScore       float64
	ScoreInputsJSON     string
	EstimatedEffort     string
	MeasurementKind     string
	RecommendedAction   string
	RelatedFindingsJSON string
}

// SEOOpportunityRecord mirrors seo_opportunities.
type SEOOpportunityRecord struct {
	ID                  uint64    `json:"id"`
	SiteID              uint64    `json:"site_id"`
	OpportunityKey      string    `json:"opportunity_key"`
	Category            string    `json:"category"`
	Title               string    `json:"title"`
	Description         string    `json:"description"`
	Evidence            string    `json:"evidence"`
	AffectedPagesJSON   string    `json:"affected_pages_json,omitempty"`
	ExpectedBenefit     string    `json:"expected_benefit"`
	Confidence          float64   `json:"confidence"`
	PriorityLevel       string    `json:"priority_level"`
	PriorityScore       float64   `json:"priority_score"`
	ScoreInputsJSON     string    `json:"score_inputs_json,omitempty"`
	EstimatedEffort     string    `json:"estimated_effort"`
	MeasurementKind     string    `json:"measurement_kind"`
	RecommendedAction   string    `json:"recommended_action"`
	RelatedFindingsJSON string    `json:"related_findings_json,omitempty"`
	Status              string    `json:"status"`
	DetectedAt          time.Time `json:"detected_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// SEOOpportunityFilter parameterizes unified opportunity queries.
type SEOOpportunityFilter struct {
	SiteID        uint64
	Category      string
	PriorityLevel string
	Status        string
	Limit         int
	Offset        int
}

// CompetitorSnapshotRecord stores publicly fetched competitor heading/topic comparisons.
type CompetitorSnapshotRecord struct {
	ID                 uint64    `json:"id"`
	SiteID             uint64    `json:"site_id"`
	CompetitorURL      string    `json:"competitor_url"`
	CompetitorDomain   string    `json:"competitor_domain"`
	StatusCode         uint16    `json:"status_code"`
	Title              string    `json:"title"`
	MetaDescription    string    `json:"meta_description"`
	H1Text             string    `json:"h1_text"`
	HeadingsJSON       string    `json:"headings_json,omitempty"`
	WordCount          uint32    `json:"word_count"`
	MatchedPillarsJSON string    `json:"matched_pillars_json,omitempty"`
	GapNotes           string    `json:"gap_notes"`
	FetchedAt          time.Time `json:"fetched_at"`
}

func (s *MySQLStore) ListServicePillars(ctx context.Context) ([]ServicePillarRecord, error) {
	const q = `SELECT id, slug, name, target_path, is_core FROM service_pillars ORDER BY is_core DESC, id ASC`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list service pillars: %w", err)
	}
	defer rows.Close()

	out := []ServicePillarRecord{}
	for rows.Next() {
		var r ServicePillarRecord
		if err := rows.Scan(&r.ID, &r.Slug, &r.Name, &r.TargetPath, &r.IsCore); err != nil {
			return nil, fmt.Errorf("scan service pillar: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) QueryGSCQueryPageStats(ctx context.Context, siteID uint64, startDate, endDate time.Time) ([]GSCQueryPageStat, error) {
	const q = `
		SELECT query_text, page_url, SUM(clicks), SUM(impressions),
		       COALESCE(SUM(position * GREATEST(impressions, 1)) / NULLIF(SUM(GREATEST(impressions, 1)), 0), 0)
		FROM gsc_daily_metrics
		WHERE site_id = ? AND metric_date BETWEEN ? AND ? AND query_text <> ''
		GROUP BY query_hash, query_text, page_url_hash, page_url
		ORDER BY SUM(impressions) DESC
		LIMIT 10000`
	rows, err := s.db.QueryContext(ctx, q, siteID, startDate.UTC().Format("2006-01-02"), endDate.UTC().Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("query gsc query-page stats: %w", err)
	}
	defer rows.Close()

	out := []GSCQueryPageStat{}
	for rows.Next() {
		var r GSCQueryPageStat
		if err := rows.Scan(&r.QueryText, &r.PageURL, &r.Clicks, &r.Impressions, &r.AvgPosition); err != nil {
			return nil, fmt.Errorf("scan gsc query-page stat: %w", err)
		}
		if r.Impressions > 0 {
			r.CTR = float64(r.Clicks) / float64(r.Impressions)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) SaveKeywordIntelligence(
	ctx context.Context,
	siteID uint64,
	tracked []TrackedKeywordInput,
	opps []KeywordOpportunityInput,
	assocs []KeywordPageAssociationInput,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save keyword intelligence tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if len(tracked) > 0 {
		const kwQ = `
			INSERT INTO keywords
				(site_id, service_pillar_id, keyword_text, keyword_hash, search_intent, geo_relevance,
				 source, is_estimated, current_position, impressions_30d, clicks_30d, target_url, priority_score)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				service_pillar_id = COALESCE(VALUES(service_pillar_id), service_pillar_id),
				search_intent = VALUES(search_intent),
				current_position = VALUES(current_position),
				impressions_30d = VALUES(impressions_30d),
				clicks_30d = VALUES(clicks_30d),
				target_url = IF(VALUES(target_url) <> '', VALUES(target_url), target_url),
				priority_score = VALUES(priority_score)`
		stmt, err := tx.PrepareContext(ctx, kwQ)
		if err != nil {
			return fmt.Errorf("prepare keyword upsert: %w", err)
		}
		for _, k := range tracked {
			txt := truncateStr(k.KeywordText, 255)
			if txt == "" {
				continue
			}
			intent := k.SearchIntent
			if intent == "" {
				intent = "commercial"
			}
			src := k.Source
			if src == "" {
				src = "gsc"
			}
			if _, err := stmt.ExecContext(ctx,
				siteID, k.ServicePillarID, txt, crypto.HashTokenSHA256(strings.ToLower(txt)),
				intent, truncateStr(k.GeoRelevance, 128), src, k.IsEstimated,
				k.CurrentPosition, k.Impressions30d, k.Clicks30d, truncateStr(k.TargetURL, 2048), k.PriorityScore,
			); err != nil {
				_ = stmt.Close()
				return fmt.Errorf("upsert keyword: %w", err)
			}
		}
		_ = stmt.Close()
	}

	if len(opps) > 0 {
		const oppQ = `
			INSERT INTO keyword_opportunities
				(site_id, service_pillar_id, query_text, query_hash, associated_page_url, page_url_hash,
				 search_intent, clicks, impressions, ctr, avg_position, prev_clicks, prev_impressions,
				 prev_avg_position, impressions_change_pct, clicks_change, position_delta,
				 opportunity_type, opportunity_score, score_breakdown_json, confidence, estimated_effort,
				 is_estimate, recommended_action, evidence, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'open')
			ON DUPLICATE KEY UPDATE
				service_pillar_id = VALUES(service_pillar_id),
				associated_page_url = VALUES(associated_page_url),
				page_url_hash = VALUES(page_url_hash),
				search_intent = VALUES(search_intent),
				clicks = VALUES(clicks),
				impressions = VALUES(impressions),
				ctr = VALUES(ctr),
				avg_position = VALUES(avg_position),
				prev_clicks = VALUES(prev_clicks),
				prev_impressions = VALUES(prev_impressions),
				prev_avg_position = VALUES(prev_avg_position),
				impressions_change_pct = VALUES(impressions_change_pct),
				clicks_change = VALUES(clicks_change),
				position_delta = VALUES(position_delta),
				opportunity_score = VALUES(opportunity_score),
				score_breakdown_json = VALUES(score_breakdown_json),
				confidence = VALUES(confidence),
				estimated_effort = VALUES(estimated_effort),
				is_estimate = VALUES(is_estimate),
				recommended_action = VALUES(recommended_action),
				evidence = VALUES(evidence)`
		stmt, err := tx.PrepareContext(ctx, oppQ)
		if err != nil {
			return fmt.Errorf("prepare keyword opportunity upsert: %w", err)
		}
		for _, o := range opps {
			qt := truncateStr(o.QueryText, 512)
			if qt == "" {
				continue
			}
			pu := truncateStr(o.AssociatedPageURL, 2048)
			pHash := ""
			if pu != "" {
				pHash = crypto.HashTokenSHA256(pu)
			}
			effort := o.EstimatedEffort
			if effort == "" {
				effort = "medium"
			}
			intent := o.SearchIntent
			if intent == "" {
				intent = "commercial"
			}
			if _, err := stmt.ExecContext(ctx,
				siteID, o.ServicePillarID, qt, crypto.HashTokenSHA256(strings.ToLower(qt)),
				pu, pHash, intent, o.Clicks, o.Impressions, o.CTR, o.AvgPosition,
				o.PrevClicks, o.PrevImpressions, o.PrevAvgPosition, o.ImpressionsChangePct,
				o.ClicksChange, o.PositionDelta, truncateStr(o.OpportunityType, 64),
				o.OpportunityScore, nullableJSON(o.ScoreBreakdownJSON), o.Confidence,
				effort, o.IsEstimate, o.RecommendedAction, o.Evidence,
			); err != nil {
				_ = stmt.Close()
				return fmt.Errorf("upsert keyword opportunity: %w", err)
			}
		}
		_ = stmt.Close()
	}

	if len(assocs) > 0 {
		const assocQ = `
			INSERT INTO keyword_page_associations
				(site_id, query_text, query_hash, page_url, page_url_hash, clicks, impressions, ctr,
				 avg_position, in_title, in_h1, is_primary_target, impression_share)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				clicks = VALUES(clicks),
				impressions = VALUES(impressions),
				ctr = VALUES(ctr),
				avg_position = VALUES(avg_position),
				in_title = VALUES(in_title),
				in_h1 = VALUES(in_h1),
				is_primary_target = VALUES(is_primary_target),
				impression_share = VALUES(impression_share)`
		stmt, err := tx.PrepareContext(ctx, assocQ)
		if err != nil {
			return fmt.Errorf("prepare keyword page assoc upsert: %w", err)
		}
		for _, a := range assocs {
			qt := truncateStr(a.QueryText, 512)
			pu := truncateStr(a.PageURL, 2048)
			if qt == "" || pu == "" {
				continue
			}
			if _, err := stmt.ExecContext(ctx,
				siteID, qt, crypto.HashTokenSHA256(strings.ToLower(qt)), pu, crypto.HashTokenSHA256(pu),
				a.Clicks, a.Impressions, a.CTR, a.AvgPosition, a.InTitle, a.InH1, a.IsPrimaryTarget, a.ImpressionShare,
			); err != nil {
				_ = stmt.Close()
				return fmt.Errorf("upsert keyword page assoc: %w", err)
			}
		}
		_ = stmt.Close()
	}

	return tx.Commit()
}

func (s *MySQLStore) ListKeywordOpportunities(ctx context.Context, filter KeywordOppFilter) ([]KeywordOpportunityRecord, int64, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	where := `ko.site_id = ?`
	args := []any{filter.SiteID}
	if filter.ServicePillarID > 0 {
		where += ` AND ko.service_pillar_id = ?`
		args = append(args, filter.ServicePillarID)
	}
	if filter.OpportunityType != "" {
		where += ` AND ko.opportunity_type = ?`
		args = append(args, filter.OpportunityType)
	}
	if filter.SearchIntent != "" {
		where += ` AND ko.search_intent = ?`
		args = append(args, filter.SearchIntent)
	}
	if filter.Status != "" {
		where += ` AND ko.status = ?`
		args = append(args, filter.Status)
	}
	if strings.TrimSpace(filter.QuerySearch) != "" {
		where += ` AND (ko.query_text LIKE ? OR ko.associated_page_url LIKE ?)`
		like := "%" + strings.TrimSpace(filter.QuerySearch) + "%"
		args = append(args, like, like)
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM keyword_opportunities ko WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count keyword opportunities: %w", err)
	}

	q := `
		SELECT ko.id, ko.site_id, ko.service_pillar_id, COALESCE(sp.name, ''), ko.query_text,
		       ko.associated_page_url, ko.search_intent, ko.clicks, ko.impressions, ko.ctr, ko.avg_position,
		       ko.prev_clicks, ko.prev_impressions, ko.prev_avg_position, ko.impressions_change_pct,
		       ko.clicks_change, ko.position_delta, ko.opportunity_type, ko.opportunity_score,
		       COALESCE(CAST(ko.score_breakdown_json AS CHAR), ''), ko.confidence, ko.estimated_effort,
		       ko.is_estimate, ko.recommended_action, ko.evidence, ko.status, ko.detected_at, ko.updated_at
		FROM keyword_opportunities ko
		LEFT JOIN service_pillars sp ON sp.id = ko.service_pillar_id
		WHERE ` + where + `
		ORDER BY ko.opportunity_score DESC, ko.impressions DESC, ko.id DESC
		LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list keyword opportunities: %w", err)
	}
	defer rows.Close()

	out := []KeywordOpportunityRecord{}
	for rows.Next() {
		var r KeywordOpportunityRecord
		var pillarID sql.NullInt64
		if err := rows.Scan(
			&r.ID, &r.SiteID, &pillarID, &r.ServicePillarName, &r.QueryText,
			&r.AssociatedPageURL, &r.SearchIntent, &r.Clicks, &r.Impressions, &r.CTR, &r.AvgPosition,
			&r.PrevClicks, &r.PrevImpressions, &r.PrevAvgPosition, &r.ImpressionsChangePct,
			&r.ClicksChange, &r.PositionDelta, &r.OpportunityType, &r.OpportunityScore,
			&r.ScoreBreakdownJSON, &r.Confidence, &r.EstimatedEffort, &r.IsEstimate,
			&r.RecommendedAction, &r.Evidence, &r.Status, &r.DetectedAt, &r.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan keyword opportunity: %w", err)
		}
		if pillarID.Valid && pillarID.Int64 > 0 {
			u := uint64(pillarID.Int64) // #nosec G115 -- guarded > 0
			r.ServicePillarID = &u
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

func (s *MySQLStore) ListKeywordPageAssociations(ctx context.Context, siteID uint64, query string, limit int) ([]KeywordPageAssociationRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	where := `site_id = ?`
	args := []any{siteID}
	if strings.TrimSpace(query) != "" {
		where += ` AND query_text LIKE ?`
		args = append(args, "%"+strings.TrimSpace(query)+"%")
	}
	args = append(args, limit)
	q := `
		SELECT id, site_id, query_text, page_url, clicks, impressions, ctr, avg_position,
		       in_title, in_h1, is_primary_target, impression_share, updated_at
		FROM keyword_page_associations
		WHERE ` + where + `
		ORDER BY impressions DESC, clicks DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list keyword page associations: %w", err)
	}
	defer rows.Close()

	out := []KeywordPageAssociationRecord{}
	for rows.Next() {
		var r KeywordPageAssociationRecord
		if err := rows.Scan(
			&r.ID, &r.SiteID, &r.QueryText, &r.PageURL, &r.Clicks, &r.Impressions, &r.CTR,
			&r.AvgPosition, &r.InTitle, &r.InH1, &r.IsPrimaryTarget, &r.ImpressionShare, &r.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan keyword page assoc: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpdateKeywordOpportunityStatus(ctx context.Context, id uint64, status string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE keyword_opportunities SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return fmt.Errorf("update keyword opportunity status: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *MySQLStore) GetLatestCachedPageSpeedAudit(ctx context.Context, siteID uint64, pageURL, strategy string, maxAge time.Duration) (PageSpeedAuditRecord, error) {
	cutoff := time.Now().UTC().Add(-maxAge)
	const q = `
		SELECT id, site_id, page_url, strategy, status, data_source,
		       performance_score, accessibility_score, best_practices_score, seo_score,
		       lab_lcp_ms, lab_cls, lab_fcp_ms, lab_speed_index_ms, lab_tbt_ms, lab_ttfb_ms,
		       field_available, field_category, field_lcp_ms, field_inp_ms, field_cls, field_fcp_ms, field_ttfb_ms,
		       COALESCE(CAST(opportunities_json AS CHAR), ''), COALESCE(CAST(diagnostics_json AS CHAR), ''),
		       error_message, audited_at
		FROM pagespeed_audits
		WHERE site_id = ? AND url_hash = ? AND strategy = ? AND status = 'completed' AND audited_at >= ?
		ORDER BY audited_at DESC
		LIMIT 1`
	return scanPageSpeedAudit(s.db.QueryRowContext(ctx, q, siteID, crypto.HashTokenSHA256(pageURL), strategy, cutoff))
}

func (s *MySQLStore) SavePageSpeedAudit(ctx context.Context, rec PageSpeedAuditRecord) (PageSpeedAuditRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PageSpeedAuditRecord{}, fmt.Errorf("begin save pagespeed audit tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	pURL := truncateStr(rec.PageURL, 2048)
	urlHash := crypto.HashTokenSHA256(pURL)
	src := rec.DataSource
	if src == "" {
		src = "pagespeed_insights_v5"
	}

	const q = `
		INSERT INTO pagespeed_audits
			(site_id, page_url, url_hash, strategy, status, data_source,
			 performance_score, accessibility_score, best_practices_score, seo_score,
			 lab_lcp_ms, lab_cls, lab_fcp_ms, lab_speed_index_ms, lab_tbt_ms, lab_ttfb_ms,
			 field_available, field_category, field_lcp_ms, field_inp_ms, field_cls, field_fcp_ms, field_ttfb_ms,
			 opportunities_json, diagnostics_json, error_message, audited_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6))`
	res, err := tx.ExecContext(ctx, q,
		rec.SiteID, pURL, urlHash, rec.Strategy, rec.Status, src,
		rec.PerformanceScore, rec.AccessibilityScore, rec.BestPracticesScore, rec.SEOScore,
		rec.LabLCPMS, rec.LabCLS, rec.LabFCPMS, rec.LabSpeedIndexMS, rec.LabTBTMS, rec.LabTTFBMS,
		rec.FieldAvailable, truncateStr(rec.FieldCategory, 64), rec.FieldLCPMS, rec.FieldINPMS,
		rec.FieldCLS, rec.FieldFCPMS, rec.FieldTTFBMS,
		nullableJSON(rec.OpportunitiesJSON), nullableJSON(rec.DiagnosticsJSON), truncateStr(rec.ErrorMessage, 512),
	)
	if err != nil {
		return PageSpeedAuditRecord{}, fmt.Errorf("insert pagespeed audit: %w", err)
	}
	id, _ := res.LastInsertId()

	if rec.Status == "completed" {
		const compatQ = `
			INSERT INTO page_performance_metrics
				(site_id, page_url, url_hash, source, strategy,
				 performance_score, accessibility_score, best_practices_score, seo_score,
				 lcp_ms, cls_score, tbt_ms, inp_ms, ttfb_ms, measured_at)
			VALUES (?, ?, ?, 'psi_api', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6))`
		lcp := rec.LabLCPMS
		cls := rec.LabCLS
		ttfb := rec.LabTTFBMS
		if _, err := tx.ExecContext(ctx, compatQ,
			rec.SiteID, pURL, urlHash, rec.Strategy,
			rec.PerformanceScore, rec.AccessibilityScore, rec.BestPracticesScore, rec.SEOScore,
			lcp, cls, rec.LabTBTMS, rec.FieldINPMS, ttfb,
		); err != nil {
			return PageSpeedAuditRecord{}, fmt.Errorf("insert compat page performance metric: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return PageSpeedAuditRecord{}, fmt.Errorf("commit pagespeed audit tx: %w", err)
	}

	if id <= 0 {
		return rec, nil
	}
	const sel = `
		SELECT id, site_id, page_url, strategy, status, data_source,
		       performance_score, accessibility_score, best_practices_score, seo_score,
		       lab_lcp_ms, lab_cls, lab_fcp_ms, lab_speed_index_ms, lab_tbt_ms, lab_ttfb_ms,
		       field_available, field_category, field_lcp_ms, field_inp_ms, field_cls, field_fcp_ms, field_ttfb_ms,
		       COALESCE(CAST(opportunities_json AS CHAR), ''), COALESCE(CAST(diagnostics_json AS CHAR), ''),
		       error_message, audited_at
		FROM pagespeed_audits WHERE id = ? LIMIT 1`
	return scanPageSpeedAudit(s.db.QueryRowContext(ctx, sel, id))
}

func (s *MySQLStore) ListPageSpeedAudits(ctx context.Context, siteID uint64, pageURL, strategy string, limit, offset int) ([]PageSpeedAuditRecord, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if offset < 0 {
		offset = 0
	}

	where := `site_id = ?`
	args := []any{siteID}
	if strings.TrimSpace(pageURL) != "" {
		where += ` AND url_hash = ?`
		args = append(args, crypto.HashTokenSHA256(strings.TrimSpace(pageURL)))
	}
	if strategy != "" {
		where += ` AND strategy = ?`
		args = append(args, strategy)
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pagespeed_audits WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count pagespeed audits: %w", err)
	}

	q := `
		SELECT id, site_id, page_url, strategy, status, data_source,
		       performance_score, accessibility_score, best_practices_score, seo_score,
		       lab_lcp_ms, lab_cls, lab_fcp_ms, lab_speed_index_ms, lab_tbt_ms, lab_ttfb_ms,
		       field_available, field_category, field_lcp_ms, field_inp_ms, field_cls, field_fcp_ms, field_ttfb_ms,
		       COALESCE(CAST(opportunities_json AS CHAR), ''), COALESCE(CAST(diagnostics_json AS CHAR), ''),
		       error_message, audited_at
		FROM pagespeed_audits
		WHERE ` + where + `
		ORDER BY audited_at DESC, id DESC
		LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list pagespeed audits: %w", err)
	}
	defer rows.Close()

	out := []PageSpeedAuditRecord{}
	for rows.Next() {
		r, err := scanPageSpeedAudit(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

func scanPageSpeedAudit(scanner interface{ Scan(...any) error }) (PageSpeedAuditRecord, error) {
	var r PageSpeedAuditRecord
	var perf, acc, bp, seo sql.NullInt64
	var lLCP, lFCP, lSI, lTBT, lTTFB sql.NullInt64
	var fLCP, fINP, fFCP, fTTFB sql.NullInt64
	var lCLS, fCLS sql.NullFloat64
	err := scanner.Scan(
		&r.ID, &r.SiteID, &r.PageURL, &r.Strategy, &r.Status, &r.DataSource,
		&perf, &acc, &bp, &seo,
		&lLCP, &lCLS, &lFCP, &lSI, &lTBT, &lTTFB,
		&r.FieldAvailable, &r.FieldCategory, &fLCP, &fINP, &fCLS, &fFCP, &fTTFB,
		&r.OpportunitiesJSON, &r.DiagnosticsJSON, &r.ErrorMessage, &r.AuditedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return PageSpeedAuditRecord{}, ErrNotFound
	}
	if err != nil {
		return PageSpeedAuditRecord{}, fmt.Errorf("scan pagespeed audit: %w", err)
	}
	r.PerformanceScore = nullIntToUint16Ptr(perf)
	r.AccessibilityScore = nullIntToUint16Ptr(acc)
	r.BestPracticesScore = nullIntToUint16Ptr(bp)
	r.SEOScore = nullIntToUint16Ptr(seo)
	r.LabLCPMS = nullIntToUint32Ptr(lLCP)
	r.LabFCPMS = nullIntToUint32Ptr(lFCP)
	r.LabSpeedIndexMS = nullIntToUint32Ptr(lSI)
	r.LabTBTMS = nullIntToUint32Ptr(lTBT)
	r.LabTTFBMS = nullIntToUint32Ptr(lTTFB)
	r.FieldLCPMS = nullIntToUint32Ptr(fLCP)
	r.FieldINPMS = nullIntToUint32Ptr(fINP)
	r.FieldFCPMS = nullIntToUint32Ptr(fFCP)
	r.FieldTTFBMS = nullIntToUint32Ptr(fTTFB)
	if lCLS.Valid {
		v := lCLS.Float64
		r.LabCLS = &v
	}
	if fCLS.Valid {
		v := fCLS.Float64
		r.FieldCLS = &v
	}
	return r, nil
}

func nullIntToUint16Ptr(n sql.NullInt64) *uint16 {
	if !n.Valid || n.Int64 < 0 || n.Int64 > 65535 {
		return nil
	}
	u := uint16(n.Int64) // #nosec G115 -- guarded bounds above
	return &u
}

func nullIntToUint32Ptr(n sql.NullInt64) *uint32 {
	if !n.Valid || n.Int64 < 0 || n.Int64 > 4294967295 {
		return nil
	}
	u := uint32(n.Int64) // #nosec G115 -- guarded bounds above
	return &u
}

func (s *MySQLStore) SaveSEOOpportunities(ctx context.Context, siteID uint64, opps []SEOOpportunityInput) error {
	if len(opps) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save seo opportunities tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const q = `
		INSERT INTO seo_opportunities
			(site_id, opportunity_key, category, title, description, evidence, affected_pages_json,
			 expected_benefit, confidence, priority_level, priority_score, score_inputs_json,
			 estimated_effort, measurement_kind, recommended_action, related_findings_json, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'open')
		ON DUPLICATE KEY UPDATE
			category = VALUES(category),
			title = VALUES(title),
			description = VALUES(description),
			evidence = VALUES(evidence),
			affected_pages_json = VALUES(affected_pages_json),
			expected_benefit = VALUES(expected_benefit),
			confidence = VALUES(confidence),
			priority_level = VALUES(priority_level),
			priority_score = VALUES(priority_score),
			score_inputs_json = VALUES(score_inputs_json),
			estimated_effort = VALUES(estimated_effort),
			measurement_kind = VALUES(measurement_kind),
			recommended_action = VALUES(recommended_action),
			related_findings_json = VALUES(related_findings_json)`
	stmt, err := tx.PrepareContext(ctx, q)
	if err != nil {
		return fmt.Errorf("prepare upsert seo opportunity: %w", err)
	}
	defer stmt.Close()

	for _, o := range opps {
		kind := o.MeasurementKind
		switch kind {
		case "observed", "calculated", "inferred", "estimated":
		default:
			kind = "calculated"
		}
		prio := o.PriorityLevel
		switch prio {
		case "critical", "high", "medium", "low", "info":
		default:
			prio = "medium"
		}
		effort := o.EstimatedEffort
		switch effort {
		case "low", "medium", "high":
		default:
			effort = "medium"
		}
		if _, err := stmt.ExecContext(ctx,
			siteID, o.OpportunityKey, truncateStr(o.Category, 64), truncateStr(o.Title, 255),
			o.Description, o.Evidence, nullableJSON(o.AffectedPagesJSON),
			truncateStr(o.ExpectedBenefit, 512), o.Confidence, prio, o.PriorityScore,
			nullableJSON(o.ScoreInputsJSON), effort, kind,
			o.RecommendedAction, nullableJSON(o.RelatedFindingsJSON),
		); err != nil {
			return fmt.Errorf("upsert seo opportunity: %w", err)
		}
	}
	return tx.Commit()
}

func (s *MySQLStore) ListSEOOpportunities(ctx context.Context, filter SEOOpportunityFilter) ([]SEOOpportunityRecord, int64, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	where := `site_id = ?`
	args := []any{filter.SiteID}
	if filter.Category != "" {
		where += ` AND category = ?`
		args = append(args, filter.Category)
	}
	if filter.PriorityLevel != "" {
		where += ` AND priority_level = ?`
		args = append(args, filter.PriorityLevel)
	}
	if filter.Status != "" {
		where += ` AND status = ?`
		args = append(args, filter.Status)
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM seo_opportunities WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count seo opportunities: %w", err)
	}

	q := `
		SELECT id, site_id, opportunity_key, category, title, description, evidence,
		       COALESCE(CAST(affected_pages_json AS CHAR), ''), expected_benefit, confidence,
		       priority_level, priority_score, COALESCE(CAST(score_inputs_json AS CHAR), ''),
		       estimated_effort, measurement_kind, recommended_action,
		       COALESCE(CAST(related_findings_json AS CHAR), ''), status, detected_at, updated_at
		FROM seo_opportunities
		WHERE ` + where + `
		ORDER BY FIELD(status, 'open', 'planned', 'in_progress', 'completed', 'dismissed'), priority_score DESC, id DESC
		LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list seo opportunities: %w", err)
	}
	defer rows.Close()

	out := []SEOOpportunityRecord{}
	for rows.Next() {
		r, err := scanSEOOpportunity(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

func (s *MySQLStore) GetSEOOpportunityByID(ctx context.Context, id uint64) (SEOOpportunityRecord, error) {
	const q = `
		SELECT id, site_id, opportunity_key, category, title, description, evidence,
		       COALESCE(CAST(affected_pages_json AS CHAR), ''), expected_benefit, confidence,
		       priority_level, priority_score, COALESCE(CAST(score_inputs_json AS CHAR), ''),
		       estimated_effort, measurement_kind, recommended_action,
		       COALESCE(CAST(related_findings_json AS CHAR), ''), status, detected_at, updated_at
		FROM seo_opportunities WHERE id = ? LIMIT 1`
	return scanSEOOpportunity(s.db.QueryRowContext(ctx, q, id))
}

func (s *MySQLStore) UpdateSEOOpportunityStatus(ctx context.Context, id uint64, status string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE seo_opportunities SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return fmt.Errorf("update seo opportunity status: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func scanSEOOpportunity(scanner interface{ Scan(...any) error }) (SEOOpportunityRecord, error) {
	var r SEOOpportunityRecord
	err := scanner.Scan(
		&r.ID, &r.SiteID, &r.OpportunityKey, &r.Category, &r.Title, &r.Description, &r.Evidence,
		&r.AffectedPagesJSON, &r.ExpectedBenefit, &r.Confidence, &r.PriorityLevel, &r.PriorityScore,
		&r.ScoreInputsJSON, &r.EstimatedEffort, &r.MeasurementKind, &r.RecommendedAction,
		&r.RelatedFindingsJSON, &r.Status, &r.DetectedAt, &r.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SEOOpportunityRecord{}, ErrNotFound
	}
	if err != nil {
		return SEOOpportunityRecord{}, fmt.Errorf("scan seo opportunity: %w", err)
	}
	return r, nil
}

func (s *MySQLStore) UpsertCompetitorSnapshot(ctx context.Context, rec CompetitorSnapshotRecord) (CompetitorSnapshotRecord, error) {
	cURL := truncateStr(rec.CompetitorURL, 2048)
	urlHash := crypto.HashTokenSHA256(cURL)
	const q = `
		INSERT INTO competitor_snapshots
			(site_id, competitor_url, url_hash, competitor_domain, status_code, title, meta_description,
			 h1_text, headings_json, word_count, matched_pillars_json, gap_notes, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6))
		ON DUPLICATE KEY UPDATE
			status_code = VALUES(status_code),
			title = VALUES(title),
			meta_description = VALUES(meta_description),
			h1_text = VALUES(h1_text),
			headings_json = VALUES(headings_json),
			word_count = VALUES(word_count),
			matched_pillars_json = VALUES(matched_pillars_json),
			gap_notes = VALUES(gap_notes),
			fetched_at = UTC_TIMESTAMP(6)`
	if _, err := s.db.ExecContext(ctx, q,
		rec.SiteID, cURL, urlHash, truncateStr(rec.CompetitorDomain, 255), rec.StatusCode,
		truncateStr(rec.Title, 512), truncateStr(rec.MetaDescription, 1024), truncateStr(rec.H1Text, 512),
		nullableJSON(rec.HeadingsJSON), rec.WordCount, nullableJSON(rec.MatchedPillarsJSON), truncateStr(rec.GapNotes, 1024),
	); err != nil {
		return CompetitorSnapshotRecord{}, fmt.Errorf("upsert competitor snapshot: %w", err)
	}
	const sel = `
		SELECT id, site_id, competitor_url, competitor_domain, status_code, title, meta_description,
		       h1_text, COALESCE(CAST(headings_json AS CHAR), ''), word_count,
		       COALESCE(CAST(matched_pillars_json AS CHAR), ''), gap_notes, fetched_at
		FROM competitor_snapshots WHERE site_id = ? AND url_hash = ? LIMIT 1`
	var out CompetitorSnapshotRecord
	err := s.db.QueryRowContext(ctx, sel, rec.SiteID, urlHash).Scan(
		&out.ID, &out.SiteID, &out.CompetitorURL, &out.CompetitorDomain, &out.StatusCode,
		&out.Title, &out.MetaDescription, &out.H1Text, &out.HeadingsJSON, &out.WordCount,
		&out.MatchedPillarsJSON, &out.GapNotes, &out.FetchedAt,
	)
	if err != nil {
		return CompetitorSnapshotRecord{}, fmt.Errorf("load saved competitor snapshot: %w", err)
	}
	return out, nil
}

func (s *MySQLStore) ListCompetitorSnapshots(ctx context.Context, siteID uint64, limit int) ([]CompetitorSnapshotRecord, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	const q = `
		SELECT id, site_id, competitor_url, competitor_domain, status_code, title, meta_description,
		       h1_text, COALESCE(CAST(headings_json AS CHAR), ''), word_count,
		       COALESCE(CAST(matched_pillars_json AS CHAR), ''), gap_notes, fetched_at
		FROM competitor_snapshots
		WHERE site_id = ?
		ORDER BY fetched_at DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list competitor snapshots: %w", err)
	}
	defer rows.Close()

	out := []CompetitorSnapshotRecord{}
	for rows.Next() {
		var r CompetitorSnapshotRecord
		if err := rows.Scan(
			&r.ID, &r.SiteID, &r.CompetitorURL, &r.CompetitorDomain, &r.StatusCode,
			&r.Title, &r.MetaDescription, &r.H1Text, &r.HeadingsJSON, &r.WordCount,
			&r.MatchedPillarsJSON, &r.GapNotes, &r.FetchedAt,
		); err != nil {
			return nil, fmt.Errorf("scan competitor snapshot: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
