package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SEOFindingInput represents a deduplicated finding produced by the technical SEO auditor.
type SEOFindingInput struct {
	CrawlRunID      uint64
	SiteID          uint64
	CrawledPageID   *uint64
	FindingKey      string
	RuleCode        string
	Severity        string
	Category        string
	Title           string
	AffectedURL     string
	Evidence        string
	Explanation     string
	Recommendation  string
	Confidence      float64
	MeasurementKind string
	LifecycleState  string
	Status          string
}

// SEOFindingRecord mirrors a canonical deduplicated finding in seo_issues.
type SEOFindingRecord struct {
	ID              uint64     `json:"id"`
	CrawlRunID      uint64     `json:"crawl_run_id"`
	SiteID          uint64     `json:"site_id"`
	CrawledPageID   *uint64    `json:"crawled_page_id,omitempty"`
	FindingKey      string     `json:"finding_key"`
	RuleCode        string     `json:"rule_code"`
	Severity        string     `json:"severity"`
	Category        string     `json:"category"`
	Title           string     `json:"title"`
	AffectedURL     string     `json:"affected_url"`
	Evidence        string     `json:"evidence"`
	Explanation     string     `json:"explanation"`
	Recommendation  string     `json:"recommendation"`
	Confidence      float64    `json:"confidence"`
	MeasurementKind string     `json:"measurement_kind"`
	Status          string     `json:"status"`
	LifecycleState  string     `json:"lifecycle_state"`
	FirstDetectedAt *time.Time `json:"first_detected_at,omitempty"`
	LastDetectedAt  *time.Time `json:"last_detected_at,omitempty"`
	OccurrenceCount uint32     `json:"occurrence_count"`
	CreatedAt       time.Time  `json:"created_at"`
}

// SEORuleResultInput stores per-rule audit summary metrics for historical comparison.
type SEORuleResultInput struct {
	RuleCode       string
	Category       string
	Severity       string
	PagesChecked   uint32
	AffectedCount  uint32
	NewCount       uint32
	RecurringCount uint32
	ResolvedCount  uint32
	RegressedCount uint32
}

// SEORuleResultRecord mirrors a row in seo_rule_results.
type SEORuleResultRecord struct {
	ID             uint64    `json:"id"`
	AuditRunID     uint64    `json:"audit_run_id"`
	CrawlRunID     uint64    `json:"crawl_run_id"`
	SiteID         uint64    `json:"site_id"`
	RuleCode       string    `json:"rule_code"`
	Category       string    `json:"category"`
	Severity       string    `json:"severity"`
	PagesChecked   uint32    `json:"pages_checked"`
	AffectedCount  uint32    `json:"affected_count"`
	NewCount       uint32    `json:"new_count"`
	RecurringCount uint32    `json:"recurring_count"`
	ResolvedCount  uint32    `json:"resolved_count"`
	RegressedCount uint32    `json:"regressed_count"`
	CreatedAt      time.Time `json:"created_at"`
}

// SEOAuditRunRecord mirrors a summary snapshot in seo_audit_runs.
type SEOAuditRunRecord struct {
	ID                uint64    `json:"id"`
	SiteID            uint64    `json:"site_id"`
	CrawlRunID        uint64    `json:"crawl_run_id"`
	HealthScore       uint16    `json:"health_score"`
	PagesEvaluated    uint32    `json:"pages_evaluated"`
	FindingsTotal     uint32    `json:"findings_total"`
	FindingsNew       uint32    `json:"findings_new"`
	FindingsRecurring uint32    `json:"findings_recurring"`
	FindingsResolved  uint32    `json:"findings_resolved"`
	FindingsRegressed uint32    `json:"findings_regressed"`
	CriticalCount     uint32    `json:"critical_count"`
	HighCount         uint32    `json:"high_count"`
	MediumCount       uint32    `json:"medium_count"`
	LowCount          uint32    `json:"low_count"`
	InfoCount         uint32    `json:"info_count"`
	RuleSummaryJSON   string    `json:"rule_summary_json,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

// AuditSaveInput packages all mutations produced by a technical SEO audit run.
type AuditSaveInput struct {
	SiteID          uint64
	CrawlRunID      uint64
	HealthScore     uint16
	PagesEvaluated  uint32
	Findings        []SEOFindingInput
	ResolvedKeys    []string
	RuleResults     []SEORuleResultInput
	RuleSummaryJSON string
}

// SEOFindingFilter parameterizes finding listing & filtering queries.
type SEOFindingFilter struct {
	SiteID    uint64
	Severity  string
	Category  string
	Status    string
	Lifecycle string
	URLSearch string
	Limit     int
	Offset    int
}

func (s *MySQLStore) ListSEOIssuesForSite(ctx context.Context, siteID uint64) ([]SEOFindingRecord, error) {
	const q = `
		SELECT id, crawl_run_id, site_id, crawled_page_id, finding_key, rule_code, severity, category,
		       title, affected_url, evidence, COALESCE(explanation, ''), recommendation, confidence,
		       measurement_kind, status, lifecycle_state, first_detected_at, last_detected_at,
		       occurrence_count, created_at
		FROM seo_issues
		WHERE site_id = ?
		ORDER BY id DESC`
	rows, err := s.db.QueryContext(ctx, q, siteID)
	if err != nil {
		return nil, fmt.Errorf("list site seo issues: %w", err)
	}
	defer rows.Close()

	out := []SEOFindingRecord{}
	for rows.Next() {
		r, err := scanSEOFinding(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) ApplySEOAuditResults(ctx context.Context, in AuditSaveInput) (SEOAuditRunRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SEOAuditRunRecord{}, fmt.Errorf("begin audit save tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var newCnt, recurCnt, regCnt uint32
	var critCnt, highCnt, medCnt, lowCnt, infoCnt uint32

	if len(in.Findings) > 0 {
		const upsertQ = `
			INSERT INTO seo_issues
				(crawl_run_id, site_id, crawled_page_id, finding_key, rule_code, severity, category,
				 title, affected_url, evidence, explanation, recommendation, confidence, measurement_kind,
				 status, lifecycle_state, first_detected_at, last_detected_at, occurrence_count)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6), 1)
			ON DUPLICATE KEY UPDATE
				crawl_run_id = VALUES(crawl_run_id),
				crawled_page_id = VALUES(crawled_page_id),
				severity = VALUES(severity),
				category = VALUES(category),
				title = VALUES(title),
				affected_url = VALUES(affected_url),
				evidence = VALUES(evidence),
				explanation = VALUES(explanation),
				recommendation = VALUES(recommendation),
				confidence = VALUES(confidence),
				measurement_kind = VALUES(measurement_kind),
				status = IF(status = 'ignored', 'ignored', 'open'),
				lifecycle_state = VALUES(lifecycle_state),
				first_detected_at = COALESCE(first_detected_at, UTC_TIMESTAMP(6)),
				last_detected_at = UTC_TIMESTAMP(6),
				occurrence_count = occurrence_count + 1`
		stmt, err := tx.PrepareContext(ctx, upsertQ)
		if err != nil {
			return SEOAuditRunRecord{}, fmt.Errorf("prepare upsert finding: %w", err)
		}
		for _, f := range in.Findings {
			status := f.Status
			if status == "" {
				status = "open"
			}
			kind := f.MeasurementKind
			if kind == "" {
				kind = "observed"
			}
			life := f.LifecycleState
			if life == "" {
				life = "new"
			}
			switch life {
			case "new":
				newCnt++
			case "recurring":
				recurCnt++
			case "regressed":
				regCnt++
			}
			switch f.Severity {
			case "critical":
				critCnt++
			case "high":
				highCnt++
			case "medium":
				medCnt++
			case "low":
				lowCnt++
			default:
				infoCnt++
			}
			if _, err := stmt.ExecContext(ctx,
				in.CrawlRunID, in.SiteID, f.CrawledPageID, f.FindingKey,
				truncateStr(f.RuleCode, 64), f.Severity, truncateStr(f.Category, 64),
				truncateStr(f.Title, 255), truncateStr(f.AffectedURL, 2048),
				f.Evidence, f.Explanation, f.Recommendation, f.Confidence, kind,
				status, life,
			); err != nil {
				_ = stmt.Close()
				return SEOAuditRunRecord{}, fmt.Errorf("upsert finding %s: %w", f.RuleCode, err)
			}
		}
		_ = stmt.Close()
	}

	resolvedCnt := uint32(len(in.ResolvedKeys)) // #nosec G115 -- slice length bounded
	if len(in.ResolvedKeys) > 0 {
		const resQ = `
			UPDATE seo_issues
			SET crawl_run_id = ?,
			    status = 'resolved',
			    lifecycle_state = 'resolved',
			    last_detected_at = UTC_TIMESTAMP(6)
			WHERE site_id = ? AND finding_key = ? AND status = 'open'`
		stmt, err := tx.PrepareContext(ctx, resQ)
		if err != nil {
			return SEOAuditRunRecord{}, fmt.Errorf("prepare resolve finding: %w", err)
		}
		for _, k := range in.ResolvedKeys {
			if _, err := stmt.ExecContext(ctx, in.CrawlRunID, in.SiteID, k); err != nil {
				_ = stmt.Close()
				return SEOAuditRunRecord{}, fmt.Errorf("resolve finding: %w", err)
			}
		}
		_ = stmt.Close()
	}

	const auditIns = `
		INSERT INTO seo_audit_runs
			(site_id, crawl_run_id, health_score, pages_evaluated, findings_total,
			 findings_new, findings_recurring, findings_resolved, findings_regressed,
			 critical_count, high_count, medium_count, low_count, info_count, rule_summary_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			health_score = VALUES(health_score),
			pages_evaluated = VALUES(pages_evaluated),
			findings_total = VALUES(findings_total),
			findings_new = VALUES(findings_new),
			findings_recurring = VALUES(findings_recurring),
			findings_resolved = VALUES(findings_resolved),
			findings_regressed = VALUES(findings_regressed),
			critical_count = VALUES(critical_count),
			high_count = VALUES(high_count),
			medium_count = VALUES(medium_count),
			low_count = VALUES(low_count),
			info_count = VALUES(info_count),
			rule_summary_json = VALUES(rule_summary_json)`
	totalFindings := uint32(len(in.Findings)) // #nosec G115 -- slice length bounded
	if _, err := tx.ExecContext(ctx, auditIns,
		in.SiteID, in.CrawlRunID, in.HealthScore, in.PagesEvaluated, totalFindings,
		newCnt, recurCnt, resolvedCnt, regCnt,
		critCnt, highCnt, medCnt, lowCnt, infoCnt, nullableJSON(in.RuleSummaryJSON),
	); err != nil {
		return SEOAuditRunRecord{}, fmt.Errorf("insert seo audit run: %w", err)
	}

	var auditRunID uint64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM seo_audit_runs WHERE crawl_run_id = ? LIMIT 1`, in.CrawlRunID).Scan(&auditRunID); err != nil {
		return SEOAuditRunRecord{}, fmt.Errorf("lookup seo audit run id: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM seo_rule_results WHERE audit_run_id = ?`, auditRunID); err != nil {
		return SEOAuditRunRecord{}, fmt.Errorf("clear rule results: %w", err)
	}

	if len(in.RuleResults) > 0 {
		const ruleIns = `
			INSERT INTO seo_rule_results
				(audit_run_id, crawl_run_id, site_id, rule_code, category, severity,
				 pages_checked, affected_count, new_count, recurring_count, resolved_count, regressed_count)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		stmt, err := tx.PrepareContext(ctx, ruleIns)
		if err != nil {
			return SEOAuditRunRecord{}, fmt.Errorf("prepare rule result insert: %w", err)
		}
		for _, rr := range in.RuleResults {
			if _, err := stmt.ExecContext(ctx,
				auditRunID, in.CrawlRunID, in.SiteID,
				truncateStr(rr.RuleCode, 64), truncateStr(rr.Category, 64), rr.Severity,
				rr.PagesChecked, rr.AffectedCount, rr.NewCount, rr.RecurringCount, rr.ResolvedCount, rr.RegressedCount,
			); err != nil {
				_ = stmt.Close()
				return SEOAuditRunRecord{}, fmt.Errorf("insert rule result: %w", err)
			}
		}
		_ = stmt.Close()
	}

	if _, err := tx.ExecContext(ctx, `UPDATE crawl_runs SET issues_found = ? WHERE id = ?`, totalFindings, in.CrawlRunID); err != nil {
		return SEOAuditRunRecord{}, fmt.Errorf("update crawl run issues count: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return SEOAuditRunRecord{}, fmt.Errorf("commit audit save tx: %w", err)
	}

	return s.GetLatestSEOAuditRun(ctx, in.SiteID)
}

func (s *MySQLStore) GetLatestSEOAuditRun(ctx context.Context, siteID uint64) (SEOAuditRunRecord, error) {
	const q = `
		SELECT id, site_id, crawl_run_id, health_score, pages_evaluated, findings_total,
		       findings_new, findings_recurring, findings_resolved, findings_regressed,
		       critical_count, high_count, medium_count, low_count, info_count,
		       COALESCE(CAST(rule_summary_json AS CHAR), ''), created_at
		FROM seo_audit_runs
		WHERE site_id = ?
		ORDER BY id DESC
		LIMIT 1`
	return scanSEOAuditRun(s.db.QueryRowContext(ctx, q, siteID))
}

func (s *MySQLStore) ListRecentSEOAuditRuns(ctx context.Context, siteID uint64, limit int) ([]SEOAuditRunRecord, error) {
	if limit <= 0 || limit > 20 {
		limit = 10
	}
	const q = `
		SELECT id, site_id, crawl_run_id, health_score, pages_evaluated, findings_total,
		       findings_new, findings_recurring, findings_resolved, findings_regressed,
		       critical_count, high_count, medium_count, low_count, info_count,
		       COALESCE(CAST(rule_summary_json AS CHAR), ''), created_at
		FROM seo_audit_runs
		WHERE site_id = ?
		ORDER BY id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list seo audit runs: %w", err)
	}
	defer rows.Close()

	out := []SEOAuditRunRecord{}
	for rows.Next() {
		r, err := scanSEOAuditRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func scanSEOAuditRun(scanner interface{ Scan(...any) error }) (SEOAuditRunRecord, error) {
	var r SEOAuditRunRecord
	err := scanner.Scan(
		&r.ID, &r.SiteID, &r.CrawlRunID, &r.HealthScore, &r.PagesEvaluated, &r.FindingsTotal,
		&r.FindingsNew, &r.FindingsRecurring, &r.FindingsResolved, &r.FindingsRegressed,
		&r.CriticalCount, &r.HighCount, &r.MediumCount, &r.LowCount, &r.InfoCount,
		&r.RuleSummaryJSON, &r.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SEOAuditRunRecord{}, ErrNotFound
	}
	if err != nil {
		return SEOAuditRunRecord{}, fmt.Errorf("scan seo audit run: %w", err)
	}
	return r, nil
}

func (s *MySQLStore) ListSEORuleResults(ctx context.Context, auditRunID uint64) ([]SEORuleResultRecord, error) {
	const q = `
		SELECT id, audit_run_id, crawl_run_id, site_id, rule_code, category, severity,
		       pages_checked, affected_count, new_count, recurring_count, resolved_count, regressed_count, created_at
		FROM seo_rule_results
		WHERE audit_run_id = ?
		ORDER BY FIELD(severity, 'critical', 'high', 'medium', 'low', 'info'), affected_count DESC`
	rows, err := s.db.QueryContext(ctx, q, auditRunID)
	if err != nil {
		return nil, fmt.Errorf("list seo rule results: %w", err)
	}
	defer rows.Close()

	out := []SEORuleResultRecord{}
	for rows.Next() {
		var r SEORuleResultRecord
		if err := rows.Scan(
			&r.ID, &r.AuditRunID, &r.CrawlRunID, &r.SiteID, &r.RuleCode, &r.Category, &r.Severity,
			&r.PagesChecked, &r.AffectedCount, &r.NewCount, &r.RecurringCount, &r.ResolvedCount, &r.RegressedCount, &r.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan seo rule result: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) ListSEOFindings(ctx context.Context, filter SEOFindingFilter) ([]SEOFindingRecord, int64, error) {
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
	if filter.Severity != "" {
		where += ` AND severity = ?`
		args = append(args, filter.Severity)
	}
	if filter.Category != "" {
		where += ` AND category = ?`
		args = append(args, filter.Category)
	}
	if filter.Status != "" {
		where += ` AND status = ?`
		args = append(args, filter.Status)
	}
	if filter.Lifecycle != "" {
		where += ` AND lifecycle_state = ?`
		args = append(args, filter.Lifecycle)
	}
	if strings.TrimSpace(filter.URLSearch) != "" {
		where += ` AND (affected_url LIKE ? OR title LIKE ?)`
		like := "%" + strings.TrimSpace(filter.URLSearch) + "%"
		args = append(args, like, like)
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM seo_issues WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count seo findings: %w", err)
	}

	q := `
		SELECT id, crawl_run_id, site_id, crawled_page_id, finding_key, rule_code, severity, category,
		       title, affected_url, evidence, COALESCE(explanation, ''), recommendation, confidence,
		       measurement_kind, status, lifecycle_state, first_detected_at, last_detected_at,
		       occurrence_count, created_at
		FROM seo_issues
		WHERE ` + where + `
		ORDER BY FIELD(status, 'open', 'ignored', 'resolved'), FIELD(severity, 'critical', 'high', 'medium', 'low', 'info'), id DESC
		LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list seo findings: %w", err)
	}
	defer rows.Close()

	out := []SEOFindingRecord{}
	for rows.Next() {
		r, err := scanSEOFinding(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

func (s *MySQLStore) GetSEOFindingByID(ctx context.Context, findingID uint64) (SEOFindingRecord, error) {
	const q = `
		SELECT id, crawl_run_id, site_id, crawled_page_id, finding_key, rule_code, severity, category,
		       title, affected_url, evidence, COALESCE(explanation, ''), recommendation, confidence,
		       measurement_kind, status, lifecycle_state, first_detected_at, last_detected_at,
		       occurrence_count, created_at
		FROM seo_issues
		WHERE id = ?
		LIMIT 1`
	return scanSEOFinding(s.db.QueryRowContext(ctx, q, findingID))
}

func (s *MySQLStore) UpdateSEOFindingStatus(ctx context.Context, findingID uint64, status string) error {
	const q = `UPDATE seo_issues SET status = ? WHERE id = ?`
	res, err := s.db.ExecContext(ctx, q, status, findingID)
	if err != nil {
		return fmt.Errorf("update seo finding status: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func scanSEOFinding(scanner interface{ Scan(...any) error }) (SEOFindingRecord, error) {
	var r SEOFindingRecord
	var pageID sql.NullInt64
	var firstAt, lastAt sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.CrawlRunID, &r.SiteID, &pageID, &r.FindingKey, &r.RuleCode, &r.Severity, &r.Category,
		&r.Title, &r.AffectedURL, &r.Evidence, &r.Explanation, &r.Recommendation, &r.Confidence,
		&r.MeasurementKind, &r.Status, &r.LifecycleState, &firstAt, &lastAt, &r.OccurrenceCount, &r.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SEOFindingRecord{}, ErrNotFound
	}
	if err != nil {
		return SEOFindingRecord{}, fmt.Errorf("scan seo finding: %w", err)
	}
	if pageID.Valid && pageID.Int64 > 0 {
		u := uint64(pageID.Int64) // #nosec G115 -- guarded > 0
		r.CrawledPageID = &u
	}
	if firstAt.Valid {
		t := firstAt.Time
		r.FirstDetectedAt = &t
	}
	if lastAt.Valid {
		t := lastAt.Time
		r.LastDetectedAt = &t
	}
	return r, nil
}
