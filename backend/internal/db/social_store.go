package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func defaultSocialChannelsForSite(siteID uint64) []SocialChannelInput {
	return []SocialChannelInput{
		{
			SiteID:      siteID,
			Platform:    "google_business_profile",
			DisplayName: "Google Business Profile",
			ProfileURL:  "https://share.google/Oq9e4uSKqNqRT9cMF",
			Handle:      "Macwell Technologies (Amreli)",
			PublishMode: "manual_copy",
			IsEnabled:   true,
		},
		{
			SiteID:      siteID,
			Platform:    "instagram",
			DisplayName: "Instagram",
			ProfileURL:  "https://www.instagram.com/macwelltechnologies/",
			Handle:      "@macwelltechnologies",
			PublishMode: "manual_copy",
			IsEnabled:   true,
		},
		{
			SiteID:      siteID,
			Platform:    "facebook",
			DisplayName: "Facebook Page",
			ProfileURL:  "",
			Handle:      "Macwell Technologies",
			PublishMode: "manual_copy",
			IsEnabled:   true,
		},
		{
			SiteID:      siteID,
			Platform:    "linkedin",
			DisplayName: "LinkedIn",
			ProfileURL:  "https://www.linkedin.com/company/macwelltechnologies/",
			Handle:      "macwelltechnologies",
			PublishMode: "manual_copy",
			IsEnabled:   true,
		},
		{
			SiteID:      siteID,
			Platform:    "x",
			DisplayName: "X (Twitter)",
			ProfileURL:  "",
			Handle:      "@macwelltech",
			PublishMode: "manual_copy",
			IsEnabled:   true,
		},
		{
			SiteID:      siteID,
			Platform:    "github",
			DisplayName: "GitHub",
			ProfileURL:  "https://github.com/Macwell-Technologies",
			Handle:      "Macwell-Technologies",
			PublishMode: "manual_copy",
			IsEnabled:   true,
		},
		{
			SiteID:      siteID,
			Platform:    "clutch",
			DisplayName: "Clutch",
			ProfileURL:  "https://clutch.co/profile/macwell-technologies",
			Handle:      "macwell-technologies",
			PublishMode: "manual_copy",
			IsEnabled:   true,
		},
	}
}

// EnsureDefaultSocialChannels seeds the core Macwell social & directory profiles idempotently.
func (s *MySQLStore) EnsureDefaultSocialChannels(ctx context.Context, siteID uint64) error {
	const q = `
		INSERT IGNORE INTO social_channels
			(site_id, platform, display_name, profile_url, handle, publish_mode, target_identifier, has_api_token, is_enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?, FALSE, ?)`
	for _, ch := range defaultSocialChannelsForSite(siteID) {
		if _, err := s.db.ExecContext(ctx, q,
			ch.SiteID, ch.Platform, ch.DisplayName, ch.ProfileURL, ch.Handle, ch.PublishMode, ch.TargetIdentifier, ch.IsEnabled,
		); err != nil {
			return fmt.Errorf("seed default social channel %s: %w", ch.Platform, err)
		}
	}
	return nil
}

func scanSocialChannel(scanner interface{ Scan(...any) error }) (SocialChannelRecord, error) {
	var r SocialChannelRecord
	var cfgEnc sql.NullString
	var lastPub sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.SiteID, &r.Platform, &r.DisplayName, &r.ProfileURL, &r.Handle,
		&r.PublishMode, &r.TargetIdentifier, &cfgEnc, &r.HasAPIToken, &r.IsEnabled,
		&r.LastStatus, &r.LastError, &lastPub, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SocialChannelRecord{}, ErrNotFound
	}
	if err != nil {
		return SocialChannelRecord{}, fmt.Errorf("scan social channel: %w", err)
	}
	if cfgEnc.Valid {
		r.ConfigEncrypted = cfgEnc.String
	}
	if lastPub.Valid {
		t := lastPub.Time
		r.LastPublishedAt = &t
	}
	return r, nil
}

const socialChannelCols = `
	id, site_id, platform, display_name, profile_url, handle, publish_mode, target_identifier,
	config_encrypted, has_api_token, is_enabled, last_status, last_error, last_published_at, created_at, updated_at`

func (s *MySQLStore) ListSocialChannels(ctx context.Context, siteID uint64) ([]SocialChannelRecord, error) {
	if err := s.EnsureDefaultSocialChannels(ctx, siteID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+socialChannelCols+` FROM social_channels WHERE site_id = ?
		ORDER BY FIELD(platform, 'google_business_profile', 'instagram', 'facebook', 'linkedin', 'x', 'github', 'clutch'), id ASC`, siteID)
	if err != nil {
		return nil, fmt.Errorf("list social channels: %w", err)
	}
	defer rows.Close()
	out := []SocialChannelRecord{}
	for rows.Next() {
		r, err := scanSocialChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) GetSocialChannel(ctx context.Context, siteID uint64, platform string) (SocialChannelRecord, error) {
	return scanSocialChannel(s.db.QueryRowContext(ctx, `
		SELECT `+socialChannelCols+` FROM social_channels WHERE site_id = ? AND platform = ? LIMIT 1`,
		siteID, strings.ToLower(strings.TrimSpace(platform))))
}

func (s *MySQLStore) UpsertSocialChannel(ctx context.Context, in SocialChannelInput) (SocialChannelRecord, error) {
	plat := truncateStr(strings.ToLower(strings.TrimSpace(in.Platform)), 64)
	mode := strings.TrimSpace(in.PublishMode)
	if mode != "official_api" {
		mode = "manual_copy"
	}
	existing, existErr := s.GetSocialChannel(ctx, in.SiteID, plat)
	cfgEnc := existing.ConfigEncrypted
	hasTok := existing.HasAPIToken
	if in.ConfigEncrypted != nil {
		cfgEnc = *in.ConfigEncrypted
		hasTok = strings.TrimSpace(cfgEnc) != ""
	}
	if in.HasAPIToken != nil {
		hasTok = *in.HasAPIToken
	}

	if errors.Is(existErr, ErrNotFound) {
		const ins = `
			INSERT INTO social_channels
				(site_id, platform, display_name, profile_url, handle, publish_mode, target_identifier, config_encrypted, has_api_token, is_enabled)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		if _, err := s.db.ExecContext(ctx, ins,
			in.SiteID, plat, truncateStr(strings.TrimSpace(in.DisplayName), 128),
			truncateStr(strings.TrimSpace(in.ProfileURL), 512), truncateStr(strings.TrimSpace(in.Handle), 128),
			mode, truncateStr(strings.TrimSpace(in.TargetIdentifier), 255), nullableStr(cfgEnc), hasTok, in.IsEnabled,
		); err != nil {
			return SocialChannelRecord{}, fmt.Errorf("insert social channel: %w", err)
		}
	} else if existErr != nil {
		return SocialChannelRecord{}, existErr
	} else {
		name := strings.TrimSpace(in.DisplayName)
		if name == "" {
			name = existing.DisplayName
		}
		const upd = `
			UPDATE social_channels
			SET display_name = ?, profile_url = ?, handle = ?, publish_mode = ?, target_identifier = ?,
			    config_encrypted = ?, has_api_token = ?, is_enabled = ?
			WHERE site_id = ? AND platform = ?`
		if _, err := s.db.ExecContext(ctx, upd,
			truncateStr(name, 128), truncateStr(strings.TrimSpace(in.ProfileURL), 512), truncateStr(strings.TrimSpace(in.Handle), 128),
			mode, truncateStr(strings.TrimSpace(in.TargetIdentifier), 255), nullableStr(cfgEnc), hasTok, in.IsEnabled,
			in.SiteID, plat,
		); err != nil {
			return SocialChannelRecord{}, fmt.Errorf("update social channel: %w", err)
		}
	}
	return s.GetSocialChannel(ctx, in.SiteID, plat)
}

func (s *MySQLStore) UpdateSocialChannelPublishState(ctx context.Context, siteID uint64, platform, status, errMsg string, publishedAt *time.Time) error {
	var pubAt sql.NullTime
	if publishedAt != nil {
		pubAt = sql.NullTime{Time: publishedAt.UTC(), Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE social_channels
		SET last_status = ?, last_error = ?, last_published_at = COALESCE(?, last_published_at)
		WHERE site_id = ? AND platform = ?`,
		truncateStr(status, 64), truncateStr(errMsg, 512), pubAt, siteID, strings.ToLower(strings.TrimSpace(platform)),
	)
	return err
}

func scanSocialPost(scanner interface{ Scan(...any) error }) (SocialPostRecord, error) {
	var r SocialPostRecord
	var createdBy sql.NullInt64
	var publishedAt sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.SiteID, &r.Title, &r.BaseContent, &r.LinkURL, &r.ImageURL,
		&r.TargetPlatformsJSON, &r.PlatformVariantsJSON, &r.PeerReviewStatus, &r.PeerReviewNotes,
		&r.PublishResultsJSON, &r.Status, &createdBy, &publishedAt, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return SocialPostRecord{}, ErrNotFound
	}
	if err != nil {
		return SocialPostRecord{}, fmt.Errorf("scan social post: %w", err)
	}
	if createdBy.Valid && createdBy.Int64 > 0 {
		v := uint64(createdBy.Int64) // #nosec G115 -- guarded > 0
		r.CreatedBy = &v
	}
	if publishedAt.Valid {
		t := publishedAt.Time
		r.PublishedAt = &t
	}
	return r, nil
}

const socialPostCols = `
	id, site_id, title, base_content, link_url, image_url,
	COALESCE(CAST(target_platforms_json AS CHAR), '[]'),
	COALESCE(CAST(platform_variants_json AS CHAR), '{}'),
	peer_review_status, COALESCE(peer_review_notes, ''),
	COALESCE(CAST(publish_results_json AS CHAR), '{}'),
	status, created_by, published_at, created_at, updated_at`

func (s *MySQLStore) CreateSocialPost(ctx context.Context, in SocialPostInput) (SocialPostRecord, error) {
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = "draft"
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO social_posts
			(site_id, title, base_content, link_url, image_url, target_platforms_json, platform_variants_json,
			 peer_review_status, peer_review_notes, publish_results_json, status, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.SiteID, truncateStr(strings.TrimSpace(in.Title), 255), in.BaseContent,
		truncateStr(strings.TrimSpace(in.LinkURL), 512), truncateStr(strings.TrimSpace(in.ImageURL), 512),
		nullableJSON(in.TargetPlatformsJSON), nullableJSON(in.PlatformVariantsJSON),
		truncateStr(in.PeerReviewStatus, 32), in.PeerReviewNotes, nullableJSON(in.PublishResultsJSON),
		status, in.CreatedBy,
	)
	if err != nil {
		return SocialPostRecord{}, fmt.Errorf("create social post: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		return SocialPostRecord{}, fmt.Errorf("invalid social post id: %d", id)
	}
	return s.GetSocialPost(ctx, uint64(id)) // #nosec G115 -- guarded > 0
}

func (s *MySQLStore) GetSocialPost(ctx context.Context, id uint64) (SocialPostRecord, error) {
	return scanSocialPost(s.db.QueryRowContext(ctx, `SELECT `+socialPostCols+` FROM social_posts WHERE id = ? LIMIT 1`, id))
}

func (s *MySQLStore) ListSocialPosts(ctx context.Context, siteID uint64, limit int) ([]SocialPostRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+socialPostCols+` FROM social_posts WHERE site_id = ? ORDER BY id DESC LIMIT ?`, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list social posts: %w", err)
	}
	defer rows.Close()
	out := []SocialPostRecord{}
	for rows.Next() {
		r, err := scanSocialPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpdateSocialPost(ctx context.Context, id uint64, status, peerStatus, peerNotes, variantsJSON, resultsJSON string, publishedAt *time.Time) (SocialPostRecord, error) {
	var pubAt sql.NullTime
	if publishedAt != nil {
		pubAt = sql.NullTime{Time: publishedAt.UTC(), Valid: true}
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE social_posts
		SET status = ?, peer_review_status = ?, peer_review_notes = ?,
		    platform_variants_json = COALESCE(?, platform_variants_json),
		    publish_results_json = COALESCE(?, publish_results_json),
		    published_at = COALESCE(?, published_at)
		WHERE id = ?`,
		status, truncateStr(peerStatus, 32), peerNotes,
		nullableJSON(variantsJSON), nullableJSON(resultsJSON), pubAt, id,
	)
	if err != nil {
		return SocialPostRecord{}, fmt.Errorf("update social post: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return SocialPostRecord{}, ErrNotFound
	}
	return s.GetSocialPost(ctx, id)
}

func nullableStr(s string) sql.NullString {
	if strings.TrimSpace(s) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
