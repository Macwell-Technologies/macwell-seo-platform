package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *MySQLStore) CreateContentBrief(ctx context.Context, in ContentBriefInput) (ContentBriefRecord, error) {
	status := in.Status
	if status == "" {
		status = "draft"
	}
	genBy := in.GeneratedBy
	if genBy == "" {
		genBy = "rules"
	}
	intent := in.SearchIntent
	if intent == "" {
		intent = "commercial"
	}
	const q = `
		INSERT INTO content_briefs
		(site_id, service_pillar_id, title, target_slug, search_intent, primary_keyword, outline_json, faq_suggestions_json, generated_by, status, created_by)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q,
		in.SiteID, in.ServicePillarID, in.Title, in.TargetSlug, intent, in.PrimaryKeyword,
		in.OutlineJSON, in.FAQSuggestionsJSON, genBy, status, in.CreatedBy,
	)
	if err != nil {
		return ContentBriefRecord{}, fmt.Errorf("insert content brief: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.getContentBriefByID(ctx, uint64(maxInt64(1, id))) // #nosec G115 -- positive id
}

func (s *MySQLStore) getContentBriefByID(ctx context.Context, id uint64) (ContentBriefRecord, error) {
	const q = `
		SELECT b.id, b.site_id, b.service_pillar_id, COALESCE(sp.name, ''), b.title, b.target_slug,
		       b.search_intent, b.primary_keyword, COALESCE(CAST(b.outline_json AS CHAR), ''),
		       COALESCE(CAST(b.faq_suggestions_json AS CHAR), ''), b.generated_by, b.status,
		       b.created_by, b.created_at, b.updated_at
		FROM content_briefs b
		LEFT JOIN service_pillars sp ON sp.id = b.service_pillar_id
		WHERE b.id = ? LIMIT 1`
	var rec ContentBriefRecord
	var pillarID, createdBy sql.NullInt64
	err := s.db.QueryRowContext(ctx, q, id).Scan(
		&rec.ID, &rec.SiteID, &pillarID, &rec.ServicePillarName, &rec.Title, &rec.TargetSlug,
		&rec.SearchIntent, &rec.PrimaryKeyword, &rec.OutlineJSON, &rec.FAQSuggestionsJSON,
		&rec.GeneratedBy, &rec.Status, &createdBy, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ContentBriefRecord{}, ErrNotFound
	}
	if err != nil {
		return ContentBriefRecord{}, fmt.Errorf("query content brief: %w", err)
	}
	rec.ServicePillarID = nullableUint64Ptr(pillarID)
	rec.CreatedBy = nullableUint64Ptr(createdBy)
	return rec, nil
}

func (s *MySQLStore) ListContentBriefs(ctx context.Context, siteID uint64, limit int) ([]ContentBriefRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT b.id, b.site_id, b.service_pillar_id, COALESCE(sp.name, ''), b.title, b.target_slug,
		       b.search_intent, b.primary_keyword, COALESCE(CAST(b.outline_json AS CHAR), ''),
		       COALESCE(CAST(b.faq_suggestions_json AS CHAR), ''), b.generated_by, b.status,
		       b.created_by, b.created_at, b.updated_at
		FROM content_briefs b
		LEFT JOIN service_pillars sp ON sp.id = b.service_pillar_id
		WHERE b.site_id = ?
		ORDER BY b.updated_at DESC, b.id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list content briefs: %w", err)
	}
	defer rows.Close()
	out := []ContentBriefRecord{}
	for rows.Next() {
		var rec ContentBriefRecord
		var pillarID, createdBy sql.NullInt64
		if err := rows.Scan(
			&rec.ID, &rec.SiteID, &pillarID, &rec.ServicePillarName, &rec.Title, &rec.TargetSlug,
			&rec.SearchIntent, &rec.PrimaryKeyword, &rec.OutlineJSON, &rec.FAQSuggestionsJSON,
			&rec.GeneratedBy, &rec.Status, &createdBy, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan content brief: %w", err)
		}
		rec.ServicePillarID = nullableUint64Ptr(pillarID)
		rec.CreatedBy = nullableUint64Ptr(createdBy)
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpdateContentBriefStatus(ctx context.Context, id uint64, status string) (ContentBriefRecord, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE content_briefs SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return ContentBriefRecord{}, fmt.Errorf("update content brief status: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, gErr := s.getContentBriefByID(ctx, id); errors.Is(gErr, ErrNotFound) {
			return ContentBriefRecord{}, ErrNotFound
		}
	}
	return s.getContentBriefByID(ctx, id)
}

func (s *MySQLStore) CreateContentCalendarItem(ctx context.Context, in ContentCalendarItemInput) (ContentCalendarItemRecord, error) {
	status := in.Status
	if status == "" {
		status = "planned"
	}
	const q = `
		INSERT INTO content_calendar_items (site_id, brief_id, title, target_url, scheduled_date, status, assigned_user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q, in.SiteID, in.BriefID, in.Title, in.TargetURL, in.ScheduledDate, status, in.AssignedUserID)
	if err != nil {
		return ContentCalendarItemRecord{}, fmt.Errorf("insert calendar item: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.getContentCalendarItemByID(ctx, uint64(maxInt64(1, id))) // #nosec G115 -- positive id
}

func (s *MySQLStore) getContentCalendarItemByID(ctx context.Context, id uint64) (ContentCalendarItemRecord, error) {
	const q = `
		SELECT id, site_id, brief_id, title, target_url, scheduled_date, status, assigned_user_id, created_at, updated_at
		FROM content_calendar_items WHERE id = ? LIMIT 1`
	var rec ContentCalendarItemRecord
	var briefID, assignedID sql.NullInt64
	var sched sql.NullTime
	err := s.db.QueryRowContext(ctx, q, id).Scan(
		&rec.ID, &rec.SiteID, &briefID, &rec.Title, &rec.TargetURL, &sched, &rec.Status, &assignedID, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ContentCalendarItemRecord{}, ErrNotFound
	}
	if err != nil {
		return ContentCalendarItemRecord{}, fmt.Errorf("query calendar item: %w", err)
	}
	rec.BriefID = nullableUint64Ptr(briefID)
	rec.AssignedUserID = nullableUint64Ptr(assignedID)
	if sched.Valid {
		t := sched.Time
		rec.ScheduledDate = &t
	}
	return rec, nil
}

func (s *MySQLStore) ListContentCalendarItems(ctx context.Context, siteID uint64, limit int) ([]ContentCalendarItemRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	const q = `
		SELECT id, site_id, brief_id, title, target_url, scheduled_date, status, assigned_user_id, created_at, updated_at
		FROM content_calendar_items
		WHERE site_id = ?
		ORDER BY COALESCE(scheduled_date, '2099-12-31') ASC, id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list calendar items: %w", err)
	}
	defer rows.Close()
	out := []ContentCalendarItemRecord{}
	for rows.Next() {
		var rec ContentCalendarItemRecord
		var briefID, assignedID sql.NullInt64
		var sched sql.NullTime
		if err := rows.Scan(
			&rec.ID, &rec.SiteID, &briefID, &rec.Title, &rec.TargetURL, &sched, &rec.Status, &assignedID, &rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan calendar item: %w", err)
		}
		rec.BriefID = nullableUint64Ptr(briefID)
		rec.AssignedUserID = nullableUint64Ptr(assignedID)
		if sched.Valid {
			t := sched.Time
			rec.ScheduledDate = &t
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpdateContentCalendarItem(ctx context.Context, id uint64, status string, scheduledDate *time.Time) (ContentCalendarItemRecord, error) {
	var err error
	var res sql.Result
	if scheduledDate != nil {
		res, err = s.db.ExecContext(ctx, `UPDATE content_calendar_items SET status = ?, scheduled_date = ? WHERE id = ?`, status, *scheduledDate, id)
	} else {
		res, err = s.db.ExecContext(ctx, `UPDATE content_calendar_items SET status = ? WHERE id = ?`, status, id)
	}
	if err != nil {
		return ContentCalendarItemRecord{}, fmt.Errorf("update calendar item: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, gErr := s.getContentCalendarItemByID(ctx, id); errors.Is(gErr, ErrNotFound) {
			return ContentCalendarItemRecord{}, ErrNotFound
		}
	}
	return s.getContentCalendarItemByID(ctx, id)
}

func (s *MySQLStore) SaveInternalLinkSuggestions(ctx context.Context, siteID uint64, items []InternalLinkSuggestionInput) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}
	existing, err := s.ListInternalLinkSuggestions(ctx, siteID, 200)
	if err != nil {
		return 0, err
	}
	seen := make(map[string]bool, len(existing))
	for _, e := range existing {
		seen[e.SourceURL+"|"+e.TargetURL] = true
	}
	inserted := 0
	const q = `
		INSERT INTO internal_link_suggestions (site_id, source_url, target_url, suggested_anchor, relevance_score, rationale, status)
		VALUES (?, ?, ?, ?, ?, ?, 'suggested')`
	for _, it := range items {
		key := it.SourceURL + "|" + it.TargetURL
		if seen[key] {
			continue
		}
		if _, err := s.db.ExecContext(ctx, q, siteID, it.SourceURL, it.TargetURL, it.SuggestedAnchor, it.RelevanceScore, it.Rationale); err != nil {
			return inserted, fmt.Errorf("insert internal link suggestion: %w", err)
		}
		seen[key] = true
		inserted++
	}
	return inserted, nil
}

func (s *MySQLStore) ListInternalLinkSuggestions(ctx context.Context, siteID uint64, limit int) ([]InternalLinkSuggestionRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	const q = `
		SELECT id, site_id, source_url, target_url, suggested_anchor, relevance_score, rationale, status, created_at
		FROM internal_link_suggestions
		WHERE site_id = ?
		ORDER BY relevance_score DESC, id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list internal link suggestions: %w", err)
	}
	defer rows.Close()
	out := []InternalLinkSuggestionRecord{}
	for rows.Next() {
		var rec InternalLinkSuggestionRecord
		if err := rows.Scan(
			&rec.ID, &rec.SiteID, &rec.SourceURL, &rec.TargetURL, &rec.SuggestedAnchor,
			&rec.RelevanceScore, &rec.Rationale, &rec.Status, &rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan internal link suggestion: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpdateInternalLinkSuggestionStatus(ctx context.Context, id uint64, status string) (InternalLinkSuggestionRecord, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE internal_link_suggestions SET status = ? WHERE id = ?`, status, id)
	if err != nil {
		return InternalLinkSuggestionRecord{}, fmt.Errorf("update internal link status: %w", err)
	}
	n, _ := res.RowsAffected()
	const q = `
		SELECT id, site_id, source_url, target_url, suggested_anchor, relevance_score, rationale, status, created_at
		FROM internal_link_suggestions WHERE id = ? LIMIT 1`
	var rec InternalLinkSuggestionRecord
	gErr := s.db.QueryRowContext(ctx, q, id).Scan(
		&rec.ID, &rec.SiteID, &rec.SourceURL, &rec.TargetURL, &rec.SuggestedAnchor,
		&rec.RelevanceScore, &rec.Rationale, &rec.Status, &rec.CreatedAt,
	)
	if errors.Is(gErr, sql.ErrNoRows) || n == 0 && errors.Is(gErr, sql.ErrNoRows) {
		return InternalLinkSuggestionRecord{}, ErrNotFound
	}
	if gErr != nil {
		return InternalLinkSuggestionRecord{}, fmt.Errorf("query internal link suggestion: %w", gErr)
	}
	return rec, nil
}

func (s *MySQLStore) UpsertBacklinkOpportunity(ctx context.Context, in BacklinkOpportunityInput) (BacklinkOpportunityRecord, error) {
	var existingID uint64
	_ = s.db.QueryRowContext(ctx, `SELECT id FROM backlink_opportunities WHERE site_id = ? AND domain = ? LIMIT 1`, in.SiteID, in.Domain).Scan(&existingID)
	if existingID > 0 {
		return s.getBacklinkOpportunityByID(ctx, existingID)
	}
	status := in.OutreachStatus
	if status == "" {
		status = "identified"
	}
	cat := in.Category
	if cat == "" {
		cat = "directory"
	}
	const q = `
		INSERT INTO backlink_opportunities
		(site_id, domain, opportunity_url, category, contact_email, outreach_status, draft_subject, draft_body, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q, in.SiteID, in.Domain, in.OpportunityURL, cat, in.ContactEmail, status, in.DraftSubject, in.DraftBody, in.Notes)
	if err != nil {
		return BacklinkOpportunityRecord{}, fmt.Errorf("insert backlink opportunity: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.getBacklinkOpportunityByID(ctx, uint64(maxInt64(1, id))) // #nosec G115 -- positive id
}

func (s *MySQLStore) getBacklinkOpportunityByID(ctx context.Context, id uint64) (BacklinkOpportunityRecord, error) {
	const q = `
		SELECT id, site_id, domain, opportunity_url, category, contact_email, outreach_status,
		       draft_subject, COALESCE(draft_body, ''), COALESCE(notes, ''), created_at, updated_at
		FROM backlink_opportunities WHERE id = ? LIMIT 1`
	var rec BacklinkOpportunityRecord
	err := s.db.QueryRowContext(ctx, q, id).Scan(
		&rec.ID, &rec.SiteID, &rec.Domain, &rec.OpportunityURL, &rec.Category,
		&rec.ContactEmail, &rec.OutreachStatus, &rec.DraftSubject, &rec.DraftBody, &rec.Notes,
		&rec.CreatedAt, &rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return BacklinkOpportunityRecord{}, ErrNotFound
	}
	if err != nil {
		return BacklinkOpportunityRecord{}, fmt.Errorf("query backlink opportunity: %w", err)
	}
	return rec, nil
}

func (s *MySQLStore) ListBacklinkOpportunities(ctx context.Context, siteID uint64, limit int) ([]BacklinkOpportunityRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT id, site_id, domain, opportunity_url, category, contact_email, outreach_status,
		       draft_subject, COALESCE(draft_body, ''), COALESCE(notes, ''), created_at, updated_at
		FROM backlink_opportunities
		WHERE site_id = ?
		ORDER BY updated_at DESC, id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list backlink opportunities: %w", err)
	}
	defer rows.Close()
	out := []BacklinkOpportunityRecord{}
	for rows.Next() {
		var rec BacklinkOpportunityRecord
		if err := rows.Scan(
			&rec.ID, &rec.SiteID, &rec.Domain, &rec.OpportunityURL, &rec.Category,
			&rec.ContactEmail, &rec.OutreachStatus, &rec.DraftSubject, &rec.DraftBody, &rec.Notes,
			&rec.CreatedAt, &rec.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan backlink opportunity: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpdateBacklinkOpportunity(ctx context.Context, id uint64, status, draftSubject, draftBody, notes string) (BacklinkOpportunityRecord, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE backlink_opportunities SET outreach_status = ?, draft_subject = ?, draft_body = ?, notes = ? WHERE id = ?`,
		status, draftSubject, draftBody, notes, id,
	)
	if err != nil {
		return BacklinkOpportunityRecord{}, fmt.Errorf("update backlink opportunity: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, gErr := s.getBacklinkOpportunityByID(ctx, id); errors.Is(gErr, ErrNotFound) {
			return BacklinkOpportunityRecord{}, ErrNotFound
		}
	}
	return s.getBacklinkOpportunityByID(ctx, id)
}

func (s *MySQLStore) ListBacklinkRecords(ctx context.Context, siteID uint64, limit int) ([]BacklinkRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT id, site_id, source_url, target_url, anchor_text, data_source, is_active, last_verified_at, created_at
		FROM backlink_records
		WHERE site_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list backlink records: %w", err)
	}
	defer rows.Close()
	out := []BacklinkRecord{}
	for rows.Next() {
		var rec BacklinkRecord
		var verified sql.NullTime
		if err := rows.Scan(
			&rec.ID, &rec.SiteID, &rec.SourceURL, &rec.TargetURL, &rec.AnchorText,
			&rec.DataSource, &rec.IsActive, &verified, &rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan backlink record: %w", err)
		}
		if verified.Valid {
			t := verified.Time
			rec.LastVerifiedAt = &t
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *MySQLStore) CreateSEOReport(ctx context.Context, in SEOReportInput) (SEOReportRecord, error) {
	periodType := in.PeriodType
	if periodType == "" {
		periodType = "monthly"
	}
	const q = `
		INSERT INTO seo_reports (site_id, period_type, period_start, period_end, report_json)
		VALUES (?, ?, ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q, in.SiteID, periodType, in.PeriodStart.UTC().Format("2006-01-02"), in.PeriodEnd.UTC().Format("2006-01-02"), in.ReportJSON)
	if err != nil {
		return SEOReportRecord{}, fmt.Errorf("insert seo report: %w", err)
	}
	id, _ := res.LastInsertId()
	const qSel = `SELECT id, site_id, period_type, period_start, period_end, CAST(report_json AS CHAR), created_at FROM seo_reports WHERE id = ? LIMIT 1`
	var rec SEOReportRecord
	if err := s.db.QueryRowContext(ctx, qSel, maxInt64(1, id)).Scan(
		&rec.ID, &rec.SiteID, &rec.PeriodType, &rec.PeriodStart, &rec.PeriodEnd, &rec.ReportJSON, &rec.CreatedAt,
	); err != nil {
		return SEOReportRecord{}, fmt.Errorf("query inserted seo report: %w", err)
	}
	return rec, nil
}

func (s *MySQLStore) ListSEOReports(ctx context.Context, siteID uint64, limit int) ([]SEOReportRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	const q = `
		SELECT id, site_id, period_type, period_start, period_end, CAST(report_json AS CHAR), created_at
		FROM seo_reports
		WHERE site_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list seo reports: %w", err)
	}
	defer rows.Close()
	out := []SEOReportRecord{}
	for rows.Next() {
		var rec SEOReportRecord
		if err := rows.Scan(
			&rec.ID, &rec.SiteID, &rec.PeriodType, &rec.PeriodStart, &rec.PeriodEnd, &rec.ReportJSON, &rec.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan seo report: %w", err)
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

func nullableUint64Ptr(v sql.NullInt64) *uint64 {
	if !v.Valid || v.Int64 <= 0 {
		return nil
	}
	u := uint64(v.Int64) // #nosec G115 -- guarded > 0 above
	return &u
}
