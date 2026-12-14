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

// CrawlRunInput holds parameters when queueing a new crawl run.
type CrawlRunInput struct {
	SiteID        uint64
	TriggerType   string
	RobotsChecked bool
	MaxPages      uint32
	MaxDepth      uint8
	DelayMS       uint32
	Concurrency   uint8
	ConfigJSON    string
	CreatedBy     *uint64
}

// CrawlRunRecord mirrors a row in crawl_runs.
type CrawlRunRecord struct {
	ID               uint64     `json:"id"`
	SiteID           uint64     `json:"site_id"`
	TriggerType      string     `json:"trigger_type"`
	Status           string     `json:"status"`
	PagesCrawled     uint32     `json:"pages_crawled"`
	URLsDiscovered   uint32     `json:"urls_discovered"`
	PagesFailed      uint32     `json:"pages_failed"`
	IssuesFound      uint32     `json:"issues_found"`
	RobotsChecked    bool       `json:"robots_checked"`
	MaxPages         uint32     `json:"max_pages"`
	MaxDepth         uint8      `json:"max_depth"`
	DelayMS          uint32     `json:"delay_ms"`
	Concurrency      uint8      `json:"concurrency"`
	SitemapURLsFound uint32     `json:"sitemap_urls_found"`
	ConfigJSON       string     `json:"config_json,omitempty"`
	ErrorMessage     string     `json:"error_message,omitempty"`
	CancelRequested  bool       `json:"cancel_requested"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	FinishedAt       *time.Time `json:"finished_at,omitempty"`
	CreatedBy        *uint64    `json:"created_by,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// CrawlQueueItemInput represents a discovered URL queued for crawling.
type CrawlQueueItemInput struct {
	URL        string
	Depth      uint8
	SourceType string
}

// CrawlQueueRecord represents a claimed frontier URL in crawl_url_queue.
type CrawlQueueRecord struct {
	ID         uint64
	CrawlRunID uint64
	URL        string
	Depth      uint8
	SourceType string
	RetryCount uint8
}

// CrawledPageInput holds parsed crawl telemetry for a single URL.
type CrawledPageInput struct {
	CrawlRunID              uint64
	SiteID                  uint64
	RequestedURL            string
	URL                     string
	FinalURL                string
	Depth                   uint8
	StatusCode              uint16
	RedirectHops            uint8
	RedirectChainJSON       string
	ContentType             string
	Title                   string
	MetaDescription         string
	CanonicalURL            string
	MetaRobots              string
	H1Text                  string
	H1Count                 uint16
	H2Count                 uint16
	H2TextsJSON             string
	WordCount               uint32
	ResponseBytes           uint32
	TTFBMS                  uint32
	InSitemap               bool
	OutboundInternalLinks   uint32
	OutboundExternalLinks   uint32
	ImagesTotal             uint32
	ImagesMissingAlt        uint32
	ImagesMissingDimensions uint32
	HasViewport             bool
	IsIndexable             bool
	ContentHash             string
	HeadersMetaJSON         string
}

// CrawledPageRecord mirrors a row in crawled_pages.
type CrawledPageRecord struct {
	ID                      uint64    `json:"id"`
	CrawlRunID              uint64    `json:"crawl_run_id"`
	SiteID                  uint64    `json:"site_id"`
	RequestedURL            string    `json:"requested_url"`
	URL                     string    `json:"url"`
	FinalURL                string    `json:"final_url"`
	Depth                   uint8     `json:"depth"`
	StatusCode              uint16    `json:"status_code"`
	RedirectHops            uint8     `json:"redirect_hops"`
	RedirectChainJSON       string    `json:"redirect_chain_json,omitempty"`
	ContentType             string    `json:"content_type"`
	Title                   string    `json:"title"`
	MetaDescription         string    `json:"meta_description"`
	CanonicalURL            string    `json:"canonical_url"`
	MetaRobots              string    `json:"meta_robots"`
	H1Text                  string    `json:"h1_text"`
	H1Count                 uint16    `json:"h1_count"`
	H2Count                 uint16    `json:"h2_count"`
	H2TextsJSON             string    `json:"h2_texts_json,omitempty"`
	WordCount               uint32    `json:"word_count"`
	ResponseBytes           uint32    `json:"response_bytes"`
	TTFBMS                  uint32    `json:"ttfb_ms"`
	InSitemap               bool      `json:"in_sitemap"`
	InboundInternalLinks    uint32    `json:"inbound_internal_links"`
	OutboundInternalLinks   uint32    `json:"outbound_internal_links"`
	OutboundExternalLinks   uint32    `json:"outbound_external_links"`
	ImagesTotal             uint32    `json:"images_total"`
	ImagesMissingAlt        uint32    `json:"images_missing_alt"`
	ImagesMissingDimensions uint32    `json:"images_missing_dimensions"`
	HasViewport             bool      `json:"has_viewport"`
	IsIndexable             bool      `json:"is_indexable"`
	ContentHash             string    `json:"content_hash"`
	HeadersMetaJSON         string    `json:"headers_meta_json,omitempty"`
	CrawledAt               time.Time `json:"crawled_at"`
}

// CrawlLinkInput stores a link extracted during crawl.
type CrawlLinkInput struct {
	TargetURL        string
	AnchorText       string
	RelAttr          string
	IsInternal       bool
	TargetStatusCode *uint16
}

// CrawlLinkRecord mirrors a row in crawl_links joined with source URL.
type CrawlLinkRecord struct {
	ID               uint64  `json:"id"`
	CrawlRunID       uint64  `json:"crawl_run_id"`
	SourcePageID     uint64  `json:"source_page_id"`
	SourceURL        string  `json:"source_url"`
	TargetURL        string  `json:"target_url"`
	TargetHash       string  `json:"target_hash"`
	AnchorText       string  `json:"anchor_text"`
	RelAttr          string  `json:"rel_attr"`
	IsInternal       bool    `json:"is_internal"`
	TargetStatusCode *uint16 `json:"target_status_code,omitempty"`
}

// CrawlAssetInput stores an image or head asset referenced on a crawled page.
type CrawlAssetInput struct {
	AssetURL      string
	AssetType     string
	AltText       string
	HasAlt        bool
	WidthAttr     string
	HeightAttr    string
	HasDimensions bool
	ContentType   string
	ContentBytes  uint32
	FormatHint    string
}

// CrawlAssetRecord mirrors a row in crawl_assets.
type CrawlAssetRecord struct {
	ID            uint64 `json:"id"`
	CrawlRunID    uint64 `json:"crawl_run_id"`
	CrawledPageID uint64 `json:"crawled_page_id"`
	PageURL       string `json:"page_url"`
	AssetURL      string `json:"asset_url"`
	AssetType     string `json:"asset_type"`
	AltText       string `json:"alt_text"`
	HasAlt        bool   `json:"has_alt"`
	WidthAttr     string `json:"width_attr"`
	HeightAttr    string `json:"height_attr"`
	HasDimensions bool   `json:"has_dimensions"`
	ContentType   string `json:"content_type"`
	ContentBytes  uint32 `json:"content_bytes"`
	FormatHint    string `json:"format_hint"`
}

// StructuredDataInput stores a JSON-LD block extracted from a crawled page.
type StructuredDataInput struct {
	SchemaType           string
	IsValidJSON          bool
	ValidationErrorsJSON string
	PayloadJSON          string
}

// StructuredDataRecord mirrors a row in structured_data_items.
type StructuredDataRecord struct {
	ID                   uint64 `json:"id"`
	CrawledPageID        uint64 `json:"crawled_page_id"`
	PageURL              string `json:"page_url"`
	SchemaType           string `json:"schema_type"`
	IsValidJSON          bool   `json:"is_valid_json"`
	ValidationErrorsJSON string `json:"validation_errors_json,omitempty"`
	PayloadJSON          string `json:"payload_json,omitempty"`
}

func truncateStr(v string, maxBytes int) string {
	v = strings.TrimSpace(v)
	if len(v) <= maxBytes {
		return v
	}
	// Trim cleanly without splitting UTF-8 sequences.
	b := []byte(v)
	if len(b) > maxBytes {
		b = b[:maxBytes]
	}
	for len(b) > 0 && (b[len(b)-1]&0xC0) == 0x80 {
		b = b[:len(b)-1]
	}
	return strings.ToValidUTF8(string(b), "")
}

func nullableJSON(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

func (s *MySQLStore) CreateCrawlRun(ctx context.Context, in CrawlRunInput) (CrawlRunRecord, error) {
	trigger := in.TriggerType
	if trigger == "" {
		trigger = "manual"
	}
	const q = `
		INSERT INTO crawl_runs
			(site_id, trigger_type, status, robots_checked, max_pages, max_depth, delay_ms, concurrency, config_json, created_by)
		VALUES (?, ?, 'queued', ?, ?, ?, ?, ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q,
		in.SiteID, trigger, in.RobotsChecked, in.MaxPages, in.MaxDepth, in.DelayMS, in.Concurrency, nullableJSON(in.ConfigJSON), in.CreatedBy,
	)
	if err != nil {
		return CrawlRunRecord{}, fmt.Errorf("create crawl run: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		return CrawlRunRecord{}, fmt.Errorf("invalid inserted crawl run id: %d err=%v", id, err)
	}
	return s.GetCrawlRun(ctx, uint64(id)) // #nosec G115 -- guarded id > 0 above
}

func (s *MySQLStore) GetCrawlRun(ctx context.Context, runID uint64) (CrawlRunRecord, error) {
	const q = `
		SELECT id, site_id, trigger_type, status, pages_crawled, urls_discovered, pages_failed, issues_found,
		       robots_checked, max_pages, max_depth, delay_ms, concurrency, sitemap_urls_found,
		       COALESCE(CAST(config_json AS CHAR), ''), error_message, cancel_requested,
		       started_at, finished_at, created_by, created_at
		FROM crawl_runs
		WHERE id = ?
		LIMIT 1`
	return scanCrawlRun(s.db.QueryRowContext(ctx, q, runID))
}

func scanCrawlRun(scanner interface{ Scan(...any) error }) (CrawlRunRecord, error) {
	var rec CrawlRunRecord
	var started, finished sql.NullTime
	var createdBy sql.NullInt64
	err := scanner.Scan(
		&rec.ID, &rec.SiteID, &rec.TriggerType, &rec.Status, &rec.PagesCrawled, &rec.URLsDiscovered,
		&rec.PagesFailed, &rec.IssuesFound, &rec.RobotsChecked, &rec.MaxPages, &rec.MaxDepth, &rec.DelayMS,
		&rec.Concurrency, &rec.SitemapURLsFound, &rec.ConfigJSON, &rec.ErrorMessage, &rec.CancelRequested,
		&started, &finished, &createdBy, &rec.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return CrawlRunRecord{}, ErrNotFound
	}
	if err != nil {
		return CrawlRunRecord{}, fmt.Errorf("scan crawl run: %w", err)
	}
	if started.Valid {
		t := started.Time
		rec.StartedAt = &t
	}
	if finished.Valid {
		t := finished.Time
		rec.FinishedAt = &t
	}
	if createdBy.Valid && createdBy.Int64 > 0 {
		u := uint64(createdBy.Int64) // #nosec G115 -- guarded > 0
		rec.CreatedBy = &u
	}
	return rec, nil
}

func (s *MySQLStore) ListCrawlRuns(ctx context.Context, siteID uint64, limit, offset int) ([]CrawlRunRecord, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM crawl_runs WHERE site_id = ?`, siteID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count crawl runs: %w", err)
	}

	const q = `
		SELECT id, site_id, trigger_type, status, pages_crawled, urls_discovered, pages_failed, issues_found,
		       robots_checked, max_pages, max_depth, delay_ms, concurrency, sitemap_urls_found,
		       COALESCE(CAST(config_json AS CHAR), ''), error_message, cancel_requested,
		       started_at, finished_at, created_by, created_at
		FROM crawl_runs
		WHERE site_id = ?
		ORDER BY id DESC
		LIMIT ? OFFSET ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list crawl runs: %w", err)
	}
	defer rows.Close()

	out := []CrawlRunRecord{}
	for rows.Next() {
		rec, err := scanCrawlRun(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, rec)
	}
	return out, total, rows.Err()
}

func (s *MySQLStore) GetLatestCompletedCrawlRun(ctx context.Context, siteID uint64) (CrawlRunRecord, error) {
	const q = `
		SELECT id, site_id, trigger_type, status, pages_crawled, urls_discovered, pages_failed, issues_found,
		       robots_checked, max_pages, max_depth, delay_ms, concurrency, sitemap_urls_found,
		       COALESCE(CAST(config_json AS CHAR), ''), error_message, cancel_requested,
		       started_at, finished_at, created_by, created_at
		FROM crawl_runs
		WHERE site_id = ? AND status = 'completed'
		ORDER BY id DESC
		LIMIT 1`
	return scanCrawlRun(s.db.QueryRowContext(ctx, q, siteID))
}

func (s *MySQLStore) UpdateCrawlRunProgress(
	ctx context.Context,
	runID uint64,
	status string,
	pagesCrawled, urlsDiscovered, pagesFailed, sitemapURLs, issuesFound uint32,
	errMsg string,
	startedAt, finishedAt *time.Time,
) error {
	const q = `
		UPDATE crawl_runs
		SET status = ?,
			pages_crawled = ?,
			urls_discovered = ?,
			pages_failed = ?,
			sitemap_urls_found = ?,
			issues_found = ?,
			error_message = ?,
			started_at = COALESCE(?, started_at),
			finished_at = COALESCE(?, finished_at)
		WHERE id = ?`
	var st, fn any
	if startedAt != nil {
		st = startedAt.UTC()
	}
	if finishedAt != nil {
		fn = finishedAt.UTC()
	}
	if _, err := s.db.ExecContext(ctx, q,
		status, pagesCrawled, urlsDiscovered, pagesFailed, sitemapURLs, issuesFound,
		truncateStr(errMsg, 1024), st, fn, runID,
	); err != nil {
		return fmt.Errorf("update crawl run progress: %w", err)
	}
	return nil
}

func (s *MySQLStore) UpdateCrawlRunConfig(ctx context.Context, runID uint64, configJSON string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE crawl_runs SET config_json = ? WHERE id = ?`, nullableJSON(configJSON), runID); err != nil {
		return fmt.Errorf("update crawl run config: %w", err)
	}
	return nil
}

func (s *MySQLStore) RequestCancelCrawlRun(ctx context.Context, runID uint64) error {
	const q = `UPDATE crawl_runs SET cancel_requested = 1 WHERE id = ? AND status IN ('queued', 'running')`
	if _, err := s.db.ExecContext(ctx, q, runID); err != nil {
		return fmt.Errorf("request cancel crawl run: %w", err)
	}
	return nil
}

func (s *MySQLStore) IsCrawlCancelRequested(ctx context.Context, runID uint64) (bool, error) {
	var cancel bool
	err := s.db.QueryRowContext(ctx, `SELECT cancel_requested FROM crawl_runs WHERE id = ? LIMIT 1`, runID).Scan(&cancel)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("check crawl cancellation: %w", err)
	}
	return cancel, nil
}

func (s *MySQLStore) ListInterruptedCrawlRuns(ctx context.Context) ([]CrawlRunRecord, error) {
	const q = `
		SELECT id, site_id, trigger_type, status, pages_crawled, urls_discovered, pages_failed, issues_found,
		       robots_checked, max_pages, max_depth, delay_ms, concurrency, sitemap_urls_found,
		       COALESCE(CAST(config_json AS CHAR), ''), error_message, cancel_requested,
		       started_at, finished_at, created_by, created_at
		FROM crawl_runs
		WHERE status IN ('queued', 'running') AND cancel_requested = 0
		ORDER BY id ASC
		LIMIT 20`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("list interrupted crawls: %w", err)
	}
	defer rows.Close()

	out := []CrawlRunRecord{}
	for rows.Next() {
		rec, err := scanCrawlRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (s *MySQLStore) EnqueueCrawlURLs(ctx context.Context, crawlRunID uint64, items []CrawlQueueItemInput) error {
	if len(items) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin enqueue crawl urls tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const q = `
		INSERT IGNORE INTO crawl_url_queue (crawl_run_id, url, url_hash, depth, source_type, status)
		VALUES (?, ?, ?, ?, ?, 'pending')`
	stmt, err := tx.PrepareContext(ctx, q)
	if err != nil {
		return fmt.Errorf("prepare enqueue crawl url: %w", err)
	}
	defer stmt.Close()

	for _, item := range items {
		u := truncateStr(item.URL, 2048)
		if u == "" {
			continue
		}
		src := item.SourceType
		if src == "" {
			src = "link"
		}
		if _, err := stmt.ExecContext(ctx, crawlRunID, u, crypto.HashTokenSHA256(u), item.Depth, src); err != nil {
			return fmt.Errorf("enqueue crawl url: %w", err)
		}
	}
	return tx.Commit()
}

func (s *MySQLStore) ClaimNextCrawlURLs(ctx context.Context, crawlRunID uint64, limit int) ([]CrawlQueueRecord, error) {
	if limit <= 0 || limit > 25 {
		limit = 5
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin claim crawl urls tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const sel = `
		SELECT id, crawl_run_id, url, depth, source_type, retry_count
		FROM crawl_url_queue
		WHERE crawl_run_id = ? AND status = 'pending'
		ORDER BY depth ASC, id ASC
		LIMIT ?
		FOR UPDATE SKIP LOCKED`
	rows, err := tx.QueryContext(ctx, sel, crawlRunID, limit)
	if err != nil {
		return nil, fmt.Errorf("select pending crawl urls: %w", err)
	}

	out := []CrawlQueueRecord{}
	for rows.Next() {
		var r CrawlQueueRecord
		if err := rows.Scan(&r.ID, &r.CrawlRunID, &r.URL, &r.Depth, &r.SourceType, &r.RetryCount); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan crawl queue item: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(out) > 0 {
		upd, err := tx.PrepareContext(ctx, `UPDATE crawl_url_queue SET status = 'processing' WHERE id = ?`)
		if err != nil {
			return nil, fmt.Errorf("prepare mark processing: %w", err)
		}
		defer upd.Close()
		for _, item := range out {
			if _, err := upd.ExecContext(ctx, item.ID); err != nil {
				return nil, fmt.Errorf("mark crawl queue processing: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit claim crawl urls: %w", err)
	}
	return out, nil
}

func (s *MySQLStore) MarkCrawlQueueURL(ctx context.Context, id uint64, status, errMsg string) error {
	const q = `UPDATE crawl_url_queue SET status = ?, error_message = ? WHERE id = ?`
	if _, err := s.db.ExecContext(ctx, q, status, truncateStr(errMsg, 512), id); err != nil {
		return fmt.Errorf("mark crawl queue url: %w", err)
	}
	return nil
}

func (s *MySQLStore) UpsertCrawledPage(ctx context.Context, in CrawledPageInput) (uint64, error) {
	normURL := truncateStr(in.URL, 2048)
	urlHash := crypto.HashTokenSHA256(normURL)
	title := truncateStr(in.Title, 512)
	titleHash := ""
	if title != "" {
		titleHash = crypto.HashTokenSHA256(strings.ToLower(title))
	}
	desc := truncateStr(in.MetaDescription, 1024)
	descHash := ""
	if desc != "" {
		descHash = crypto.HashTokenSHA256(strings.ToLower(desc))
	}

	const q = `
		INSERT INTO crawled_pages
			(crawl_run_id, site_id, requested_url, url, url_hash, final_url, depth, status_code, redirect_hops,
			 redirect_chain_json, content_type, title, title_hash, meta_description, description_hash,
			 canonical_url, meta_robots, h1_text, h1_count, h2_count, h2_texts_json, word_count,
			 response_bytes, ttfb_ms, in_sitemap, outbound_internal_links, outbound_external_links,
			 images_total, images_missing_alt, images_missing_dimensions, has_viewport, is_indexable,
			 content_hash, headers_meta_json, crawled_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6))
		ON DUPLICATE KEY UPDATE
			final_url = VALUES(final_url),
			status_code = VALUES(status_code),
			redirect_hops = VALUES(redirect_hops),
			redirect_chain_json = VALUES(redirect_chain_json),
			content_type = VALUES(content_type),
			title = VALUES(title),
			title_hash = VALUES(title_hash),
			meta_description = VALUES(meta_description),
			description_hash = VALUES(description_hash),
			canonical_url = VALUES(canonical_url),
			meta_robots = VALUES(meta_robots),
			h1_text = VALUES(h1_text),
			h1_count = VALUES(h1_count),
			h2_count = VALUES(h2_count),
			h2_texts_json = VALUES(h2_texts_json),
			word_count = VALUES(word_count),
			response_bytes = VALUES(response_bytes),
			ttfb_ms = VALUES(ttfb_ms),
			in_sitemap = GREATEST(in_sitemap, VALUES(in_sitemap)),
			outbound_internal_links = VALUES(outbound_internal_links),
			outbound_external_links = VALUES(outbound_external_links),
			images_total = VALUES(images_total),
			images_missing_alt = VALUES(images_missing_alt),
			images_missing_dimensions = VALUES(images_missing_dimensions),
			has_viewport = VALUES(has_viewport),
			is_indexable = VALUES(is_indexable),
			content_hash = VALUES(content_hash),
			headers_meta_json = VALUES(headers_meta_json),
			crawled_at = UTC_TIMESTAMP(6)`

	_, err := s.db.ExecContext(ctx, q,
		in.CrawlRunID, in.SiteID, truncateStr(in.RequestedURL, 2048), normURL, urlHash,
		truncateStr(in.FinalURL, 2048), in.Depth, in.StatusCode, in.RedirectHops,
		nullableJSON(in.RedirectChainJSON), truncateStr(in.ContentType, 128), title, titleHash,
		desc, descHash, truncateStr(in.CanonicalURL, 2048), truncateStr(in.MetaRobots, 128),
		truncateStr(in.H1Text, 512), in.H1Count, in.H2Count, nullableJSON(in.H2TextsJSON),
		in.WordCount, in.ResponseBytes, in.TTFBMS, in.InSitemap,
		in.OutboundInternalLinks, in.OutboundExternalLinks, in.ImagesTotal,
		in.ImagesMissingAlt, in.ImagesMissingDimensions, in.HasViewport, in.IsIndexable,
		truncateStr(in.ContentHash, 64), nullableJSON(in.HeadersMetaJSON),
	)
	if err != nil {
		return 0, fmt.Errorf("upsert crawled page: %w", err)
	}

	var id uint64
	if err := s.db.QueryRowContext(ctx, `SELECT id FROM crawled_pages WHERE crawl_run_id = ? AND url_hash = ? LIMIT 1`, in.CrawlRunID, urlHash).Scan(&id); err != nil {
		return 0, fmt.Errorf("lookup crawled page id: %w", err)
	}
	return id, nil
}

func (s *MySQLStore) ReplacePageLinksAndAssets(
	ctx context.Context,
	crawlRunID, pageID uint64,
	links []CrawlLinkInput,
	assets []CrawlAssetInput,
	structuredData []StructuredDataInput,
) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin page artifacts tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM crawl_links WHERE crawl_run_id = ? AND source_page_id = ?`, crawlRunID, pageID); err != nil {
		return fmt.Errorf("clear crawl links: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM crawl_assets WHERE crawl_run_id = ? AND crawled_page_id = ?`, crawlRunID, pageID); err != nil {
		return fmt.Errorf("clear crawl assets: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM structured_data_items WHERE crawled_page_id = ?`, pageID); err != nil {
		return fmt.Errorf("clear structured data: %w", err)
	}

	if len(links) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO crawl_links (crawl_run_id, source_page_id, target_url, target_hash, anchor_text, rel_attr, is_internal, target_status_code)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare insert crawl link: %w", err)
		}
		for _, l := range links {
			tURL := truncateStr(l.TargetURL, 2048)
			if tURL == "" {
				continue
			}
			if _, err := stmt.ExecContext(ctx,
				crawlRunID, pageID, tURL, crypto.HashTokenSHA256(tURL),
				truncateStr(l.AnchorText, 512), truncateStr(l.RelAttr, 128), l.IsInternal, l.TargetStatusCode,
			); err != nil {
				_ = stmt.Close()
				return fmt.Errorf("insert crawl link: %w", err)
			}
		}
		_ = stmt.Close()
	}

	if len(assets) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO crawl_assets
				(crawl_run_id, crawled_page_id, asset_url, asset_hash, asset_type, alt_text, has_alt, width_attr, height_attr, has_dimensions, content_type, content_bytes, format_hint)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare insert crawl asset: %w", err)
		}
		for _, a := range assets {
			aURL := truncateStr(a.AssetURL, 2048)
			if aURL == "" {
				continue
			}
			aType := a.AssetType
			if aType == "" {
				aType = "image"
			}
			if _, err := stmt.ExecContext(ctx,
				crawlRunID, pageID, aURL, crypto.HashTokenSHA256(aURL), aType,
				truncateStr(a.AltText, 512), a.HasAlt, truncateStr(a.WidthAttr, 32), truncateStr(a.HeightAttr, 32),
				a.HasDimensions, truncateStr(a.ContentType, 128), a.ContentBytes, truncateStr(a.FormatHint, 32),
			); err != nil {
				_ = stmt.Close()
				return fmt.Errorf("insert crawl asset: %w", err)
			}
		}
		_ = stmt.Close()
	}

	if len(structuredData) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO structured_data_items (crawled_page_id, schema_type, is_valid_json, validation_errors_json, payload_json)
			VALUES (?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("prepare insert structured data: %w", err)
		}
		for _, sd := range structuredData {
			if _, err := stmt.ExecContext(ctx,
				pageID, truncateStr(sd.SchemaType, 128), sd.IsValidJSON,
				nullableJSON(sd.ValidationErrorsJSON), nullableJSON(sd.PayloadJSON),
			); err != nil {
				_ = stmt.Close()
				return fmt.Errorf("insert structured data: %w", err)
			}
		}
		_ = stmt.Close()
	}

	return tx.Commit()
}

func (s *MySQLStore) UpdatePageInboundCounts(ctx context.Context, crawlRunID uint64) error {
	// Update target status codes on internal links using crawled pages from the same run.
	const linkStatusQ = `
		UPDATE crawl_links cl
		INNER JOIN crawled_pages cp
			ON cp.crawl_run_id = cl.crawl_run_id AND cp.url_hash = cl.target_hash
		SET cl.target_status_code = cp.status_code
		WHERE cl.crawl_run_id = ? AND cl.is_internal = 1`
	if _, err := s.db.ExecContext(ctx, linkStatusQ, crawlRunID); err != nil {
		return fmt.Errorf("update internal link target status: %w", err)
	}

	const inboundQ = `
		UPDATE crawled_pages cp
		LEFT JOIN (
			SELECT cl.target_hash, COUNT(DISTINCT cl.source_page_id) AS cnt
			FROM crawl_links cl
			WHERE cl.crawl_run_id = ? AND cl.is_internal = 1
			GROUP BY cl.target_hash
		) agg ON agg.target_hash = cp.url_hash
		SET cp.inbound_internal_links = COALESCE(agg.cnt, 0)
		WHERE cp.crawl_run_id = ?`
	if _, err := s.db.ExecContext(ctx, inboundQ, crawlRunID, crawlRunID); err != nil {
		return fmt.Errorf("update inbound link counts: %w", err)
	}
	return nil
}

func (s *MySQLStore) ListCrawledPages(ctx context.Context, crawlRunID uint64, statusFilter, search string, limit, offset int) ([]CrawledPageRecord, int64, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	where := `crawl_run_id = ?`
	args := []any{crawlRunID}
	switch statusFilter {
	case "errors":
		where += ` AND (status_code = 0 OR status_code >= 400)`
	case "redirects":
		where += ` AND redirect_hops > 0`
	case "noindex":
		where += ` AND is_indexable = 0`
	case "ok":
		where += ` AND status_code >= 200 AND status_code < 300`
	}
	if strings.TrimSpace(search) != "" {
		like := "%" + strings.TrimSpace(search) + "%"
		where += ` AND (url LIKE ? OR title LIKE ?)`
		args = append(args, like, like)
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM crawled_pages WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count crawled pages: %w", err)
	}

	q := `
		SELECT id, crawl_run_id, site_id, requested_url, url, final_url, depth, status_code, redirect_hops,
		       COALESCE(CAST(redirect_chain_json AS CHAR), ''), content_type, title, meta_description,
		       canonical_url, meta_robots, h1_text, h1_count, h2_count, COALESCE(CAST(h2_texts_json AS CHAR), ''),
		       word_count, response_bytes, ttfb_ms, in_sitemap, inbound_internal_links,
		       outbound_internal_links, outbound_external_links, images_total, images_missing_alt,
		       images_missing_dimensions, has_viewport, is_indexable, content_hash,
		       COALESCE(CAST(headers_meta_json AS CHAR), ''), crawled_at
		FROM crawled_pages
		WHERE ` + where + `
		ORDER BY depth ASC, id ASC
		LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list crawled pages: %w", err)
	}
	defer rows.Close()

	out := []CrawledPageRecord{}
	for rows.Next() {
		p, err := scanCrawledPage(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func (s *MySQLStore) ListAllCrawledPagesForRun(ctx context.Context, crawlRunID uint64) ([]CrawledPageRecord, error) {
	const q = `
		SELECT id, crawl_run_id, site_id, requested_url, url, final_url, depth, status_code, redirect_hops,
		       COALESCE(CAST(redirect_chain_json AS CHAR), ''), content_type, title, meta_description,
		       canonical_url, meta_robots, h1_text, h1_count, h2_count, COALESCE(CAST(h2_texts_json AS CHAR), ''),
		       word_count, response_bytes, ttfb_ms, in_sitemap, inbound_internal_links,
		       outbound_internal_links, outbound_external_links, images_total, images_missing_alt,
		       images_missing_dimensions, has_viewport, is_indexable, content_hash,
		       COALESCE(CAST(headers_meta_json AS CHAR), ''), crawled_at
		FROM crawled_pages
		WHERE crawl_run_id = ?
		ORDER BY id ASC
		LIMIT 5000`
	rows, err := s.db.QueryContext(ctx, q, crawlRunID)
	if err != nil {
		return nil, fmt.Errorf("list all crawled pages: %w", err)
	}
	defer rows.Close()

	out := []CrawledPageRecord{}
	for rows.Next() {
		p, err := scanCrawledPage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func scanCrawledPage(scanner interface{ Scan(...any) error }) (CrawledPageRecord, error) {
	var p CrawledPageRecord
	err := scanner.Scan(
		&p.ID, &p.CrawlRunID, &p.SiteID, &p.RequestedURL, &p.URL, &p.FinalURL, &p.Depth,
		&p.StatusCode, &p.RedirectHops, &p.RedirectChainJSON, &p.ContentType, &p.Title,
		&p.MetaDescription, &p.CanonicalURL, &p.MetaRobots, &p.H1Text, &p.H1Count, &p.H2Count,
		&p.H2TextsJSON, &p.WordCount, &p.ResponseBytes, &p.TTFBMS, &p.InSitemap,
		&p.InboundInternalLinks, &p.OutboundInternalLinks, &p.OutboundExternalLinks,
		&p.ImagesTotal, &p.ImagesMissingAlt, &p.ImagesMissingDimensions, &p.HasViewport,
		&p.IsIndexable, &p.ContentHash, &p.HeadersMetaJSON, &p.CrawledAt,
	)
	if err != nil {
		return CrawledPageRecord{}, fmt.Errorf("scan crawled page: %w", err)
	}
	return p, nil
}

func (s *MySQLStore) ListCrawlLinksForRun(ctx context.Context, crawlRunID uint64) ([]CrawlLinkRecord, error) {
	const q = `
		SELECT cl.id, cl.crawl_run_id, cl.source_page_id, cp.url, cl.target_url, cl.target_hash,
		       cl.anchor_text, cl.rel_attr, cl.is_internal, cl.target_status_code
		FROM crawl_links cl
		INNER JOIN crawled_pages cp ON cp.id = cl.source_page_id
		WHERE cl.crawl_run_id = ?
		ORDER BY cl.id ASC
		LIMIT 20000`
	rows, err := s.db.QueryContext(ctx, q, crawlRunID)
	if err != nil {
		return nil, fmt.Errorf("list crawl links: %w", err)
	}
	defer rows.Close()

	out := []CrawlLinkRecord{}
	for rows.Next() {
		var r CrawlLinkRecord
		var status sql.NullInt64
		if err := rows.Scan(
			&r.ID, &r.CrawlRunID, &r.SourcePageID, &r.SourceURL, &r.TargetURL, &r.TargetHash,
			&r.AnchorText, &r.RelAttr, &r.IsInternal, &status,
		); err != nil {
			return nil, fmt.Errorf("scan crawl link: %w", err)
		}
		if status.Valid && status.Int64 >= 0 && status.Int64 <= 65535 {
			u := uint16(status.Int64) // #nosec G115 -- bounded above
			r.TargetStatusCode = &u
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) ListCrawlAssetsForRun(ctx context.Context, crawlRunID uint64) ([]CrawlAssetRecord, error) {
	const q = `
		SELECT ca.id, ca.crawl_run_id, ca.crawled_page_id, cp.url, ca.asset_url, ca.asset_type,
		       ca.alt_text, ca.has_alt, ca.width_attr, ca.height_attr, ca.has_dimensions,
		       ca.content_type, ca.content_bytes, ca.format_hint
		FROM crawl_assets ca
		INNER JOIN crawled_pages cp ON cp.id = ca.crawled_page_id
		WHERE ca.crawl_run_id = ?
		ORDER BY ca.id ASC
		LIMIT 10000`
	rows, err := s.db.QueryContext(ctx, q, crawlRunID)
	if err != nil {
		return nil, fmt.Errorf("list crawl assets: %w", err)
	}
	defer rows.Close()

	out := []CrawlAssetRecord{}
	for rows.Next() {
		var r CrawlAssetRecord
		if err := rows.Scan(
			&r.ID, &r.CrawlRunID, &r.CrawledPageID, &r.PageURL, &r.AssetURL, &r.AssetType,
			&r.AltText, &r.HasAlt, &r.WidthAttr, &r.HeightAttr, &r.HasDimensions,
			&r.ContentType, &r.ContentBytes, &r.FormatHint,
		); err != nil {
			return nil, fmt.Errorf("scan crawl asset: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) ListStructuredDataForRun(ctx context.Context, crawlRunID uint64) ([]StructuredDataRecord, error) {
	const q = `
		SELECT sd.id, sd.crawled_page_id, cp.url, sd.schema_type, sd.is_valid_json,
		       COALESCE(CAST(sd.validation_errors_json AS CHAR), ''),
		       COALESCE(CAST(sd.payload_json AS CHAR), '')
		FROM structured_data_items sd
		INNER JOIN crawled_pages cp ON cp.id = sd.crawled_page_id
		WHERE cp.crawl_run_id = ?
		ORDER BY sd.id ASC
		LIMIT 5000`
	rows, err := s.db.QueryContext(ctx, q, crawlRunID)
	if err != nil {
		return nil, fmt.Errorf("list structured data: %w", err)
	}
	defer rows.Close()

	out := []StructuredDataRecord{}
	for rows.Next() {
		var r StructuredDataRecord
		if err := rows.Scan(
			&r.ID, &r.CrawledPageID, &r.PageURL, &r.SchemaType, &r.IsValidJSON,
			&r.ValidationErrorsJSON, &r.PayloadJSON,
		); err != nil {
			return nil, fmt.Errorf("scan structured data: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
