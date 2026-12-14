package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *MySQLStore) GetOrCreateAgentConfig(ctx context.Context, siteID uint64, def AgentConfigInput) (AgentConfigRecord, error) {
	owner := truncateStr(strings.TrimSpace(def.AuthorizedRepoOwner), 128)
	if owner == "" {
		owner = "Macwell-Technologies"
	}
	repo := truncateStr(strings.TrimSpace(def.AuthorizedRepoName), 128)
	if repo == "" {
		repo = "macwell-seo-platform"
	}
	branch := truncateStr(strings.TrimSpace(def.BaseBranch), 128)
	if branch == "" {
		branch = "main"
	}
	tz := truncateStr(strings.TrimSpace(def.Timezone), 64)
	if tz == "" {
		tz = "Asia/Kolkata"
	}
	concur := def.MaxConcurrentTasks
	if concur == 0 {
		concur = 2
	}
	dailyCap := def.MaxDailyGitHubChanges
	if dailyCap == 0 {
		dailyCap = 5
	}
	memMB := def.MemorySoftLimitMB
	if memMB == 0 {
		memMB = 750
	}
	cpuLimit := def.CPULoadThreshold
	if cpuLimit <= 0 {
		cpuLimit = 3.2
	}
	allowedCats := def.AllowedAutoCategories
	if strings.TrimSpace(allowedCats) == "" {
		allowedCats = `["meta_title","meta_description","broken_internal_link","internal_link","image_alt","json_ld_syntax","metadata_fix"]`
	}

	const insQ = `
		INSERT IGNORE INTO agent_configs
			(site_id, enabled, auto_execute_low_risk, allow_medium_risk_auto, require_pr_for_changes,
			 auto_merge_low_risk_pr, require_peer_review, auto_discover_competitors,
			 authorized_repo_owner, authorized_repo_name, base_branch, timezone, max_concurrent_tasks,
			 max_daily_github_changes, memory_soft_limit_mb, cpu_load_threshold, allowed_auto_categories_json, quiet_hours_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if _, err := s.db.ExecContext(ctx, insQ,
		siteID, def.Enabled, def.AutoExecuteLowRisk, def.AllowMediumRiskAuto, def.RequirePRForChanges,
		def.AutoMergeLowRiskPR, def.RequirePeerReview, def.AutoDiscoverCompetitors,
		owner, repo, branch, tz, concur, dailyCap, memMB, cpuLimit, nullableJSON(allowedCats), nullableJSON(def.QuietHoursJSON),
	); err != nil {
		return AgentConfigRecord{}, fmt.Errorf("ensure agent config: %w", err)
	}

	const selQ = `
		SELECT id, site_id, enabled, auto_execute_low_risk, allow_medium_risk_auto, require_pr_for_changes,
		       auto_merge_low_risk_pr, require_peer_review, auto_discover_competitors,
		       authorized_repo_owner, authorized_repo_name, base_branch, timezone, max_concurrent_tasks,
		       max_daily_github_changes, memory_soft_limit_mb, cpu_load_threshold,
		       COALESCE(CAST(allowed_auto_categories_json AS CHAR), '[]'),
		       COALESCE(CAST(quiet_hours_json AS CHAR), ''), updated_by, created_at, updated_at
		FROM agent_configs WHERE site_id = ? LIMIT 1`
	var rec AgentConfigRecord
	var updatedBy sql.NullInt64
	err := s.db.QueryRowContext(ctx, selQ, siteID).Scan(
		&rec.ID, &rec.SiteID, &rec.Enabled, &rec.AutoExecuteLowRisk, &rec.AllowMediumRiskAuto, &rec.RequirePRForChanges,
		&rec.AutoMergeLowRiskPR, &rec.RequirePeerReview, &rec.AutoDiscoverCompetitors,
		&rec.AuthorizedRepoOwner, &rec.AuthorizedRepoName, &rec.BaseBranch, &rec.Timezone, &rec.MaxConcurrentTasks,
		&rec.MaxDailyGitHubChanges, &rec.MemorySoftLimitMB, &rec.CPULoadThreshold, &rec.AllowedAutoCategories,
		&rec.QuietHoursJSON, &updatedBy, &rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return AgentConfigRecord{}, fmt.Errorf("load agent config: %w", err)
	}
	if updatedBy.Valid && updatedBy.Int64 > 0 {
		u := uint64(updatedBy.Int64) // #nosec G115 -- guarded > 0
		rec.UpdatedBy = &u
	}
	return rec, nil
}

func (s *MySQLStore) UpdateAgentConfig(ctx context.Context, siteID uint64, patch AgentConfigUpdate, updatedBy uint64) (AgentConfigRecord, error) {
	cur, err := s.GetOrCreateAgentConfig(ctx, siteID, AgentConfigInput{Enabled: true, RequirePRForChanges: true})
	if err != nil {
		return AgentConfigRecord{}, err
	}
	if patch.Enabled != nil {
		cur.Enabled = *patch.Enabled
	}
	if patch.AutoExecuteLowRisk != nil {
		cur.AutoExecuteLowRisk = *patch.AutoExecuteLowRisk
	}
	if patch.AllowMediumRiskAuto != nil {
		cur.AllowMediumRiskAuto = *patch.AllowMediumRiskAuto
	}
	if patch.RequirePRForChanges != nil {
		cur.RequirePRForChanges = *patch.RequirePRForChanges
	}
	if patch.AutoMergeLowRiskPR != nil {
		cur.AutoMergeLowRiskPR = *patch.AutoMergeLowRiskPR
	}
	if patch.RequirePeerReview != nil {
		cur.RequirePeerReview = *patch.RequirePeerReview
	}
	if patch.AutoDiscoverCompetitors != nil {
		cur.AutoDiscoverCompetitors = *patch.AutoDiscoverCompetitors
	}
	if patch.AuthorizedRepoOwner != nil && strings.TrimSpace(*patch.AuthorizedRepoOwner) != "" {
		cur.AuthorizedRepoOwner = truncateStr(strings.TrimSpace(*patch.AuthorizedRepoOwner), 128)
	}
	if patch.AuthorizedRepoName != nil && strings.TrimSpace(*patch.AuthorizedRepoName) != "" {
		cur.AuthorizedRepoName = truncateStr(strings.TrimSpace(*patch.AuthorizedRepoName), 128)
	}
	if patch.BaseBranch != nil && strings.TrimSpace(*patch.BaseBranch) != "" {
		cur.BaseBranch = truncateStr(strings.TrimSpace(*patch.BaseBranch), 128)
	}
	if patch.Timezone != nil && strings.TrimSpace(*patch.Timezone) != "" {
		cur.Timezone = truncateStr(strings.TrimSpace(*patch.Timezone), 64)
	}
	if patch.MaxConcurrentTasks != nil && *patch.MaxConcurrentTasks > 0 && *patch.MaxConcurrentTasks <= 4 {
		cur.MaxConcurrentTasks = *patch.MaxConcurrentTasks
	}
	if patch.MaxDailyGitHubChanges != nil && *patch.MaxDailyGitHubChanges <= 50 {
		cur.MaxDailyGitHubChanges = *patch.MaxDailyGitHubChanges
	}
	if patch.MemorySoftLimitMB != nil && *patch.MemorySoftLimitMB >= 256 && *patch.MemorySoftLimitMB <= 2048 {
		cur.MemorySoftLimitMB = *patch.MemorySoftLimitMB
	}
	if patch.CPULoadThreshold != nil && *patch.CPULoadThreshold >= 0.5 && *patch.CPULoadThreshold <= 16.0 {
		cur.CPULoadThreshold = *patch.CPULoadThreshold
	}
	if patch.AllowedAutoCategories != nil && strings.TrimSpace(*patch.AllowedAutoCategories) != "" {
		cur.AllowedAutoCategories = *patch.AllowedAutoCategories
	}

	const updQ = `
		UPDATE agent_configs
		SET enabled = ?, auto_execute_low_risk = ?, allow_medium_risk_auto = ?, require_pr_for_changes = ?,
		    auto_merge_low_risk_pr = ?, require_peer_review = ?, auto_discover_competitors = ?,
		    authorized_repo_owner = ?, authorized_repo_name = ?, base_branch = ?, timezone = ?,
		    max_concurrent_tasks = ?, max_daily_github_changes = ?, memory_soft_limit_mb = ?,
		    cpu_load_threshold = ?, allowed_auto_categories_json = ?, updated_by = ?
		WHERE site_id = ?`
	if _, err := s.db.ExecContext(ctx, updQ,
		cur.Enabled, cur.AutoExecuteLowRisk, cur.AllowMediumRiskAuto, cur.RequirePRForChanges,
		cur.AutoMergeLowRiskPR, cur.RequirePeerReview, cur.AutoDiscoverCompetitors,
		cur.AuthorizedRepoOwner, cur.AuthorizedRepoName, cur.BaseBranch, cur.Timezone,
		cur.MaxConcurrentTasks, cur.MaxDailyGitHubChanges, cur.MemorySoftLimitMB,
		cur.CPULoadThreshold, nullableJSON(cur.AllowedAutoCategories), updatedBy, siteID,
	); err != nil {
		return AgentConfigRecord{}, fmt.Errorf("update agent config: %w", err)
	}
	return s.GetOrCreateAgentConfig(ctx, siteID, AgentConfigInput{})
}

func (s *MySQLStore) SeedAgentScheduledJobs(ctx context.Context, siteID uint64, jobs []AgentScheduledJobInput) error {
	if len(jobs) == 0 {
		return nil
	}
	const q = `
		INSERT IGNORE INTO agent_scheduled_jobs
			(site_id, job_key, display_name, description, cadence, schedule_spec, timezone, is_enabled,
			 priority, timeout_seconds, max_retries, next_run_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin seed jobs tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, q)
	if err != nil {
		return fmt.Errorf("prepare seed jobs: %w", err)
	}
	defer stmt.Close()
	for _, j := range jobs {
		tz := j.Timezone
		if tz == "" {
			tz = "Asia/Kolkata"
		}
		if _, err := stmt.ExecContext(ctx,
			siteID, truncateStr(j.JobKey, 64), truncateStr(j.DisplayName, 128), truncateStr(j.Description, 512),
			j.Cadence, truncateStr(j.ScheduleSpec, 64), tz, j.IsEnabled, j.Priority, j.TimeoutSeconds, j.MaxRetries, j.NextRunAt.UTC(),
		); err != nil {
			return fmt.Errorf("seed job %s: %w", j.JobKey, err)
		}
	}
	return tx.Commit()
}

func (s *MySQLStore) ListAgentScheduledJobs(ctx context.Context, siteID uint64) ([]AgentScheduledJobRecord, error) {
	const q = `
		SELECT id, site_id, job_key, display_name, description, cadence, schedule_spec, timezone, is_enabled,
		       priority, timeout_seconds, max_retries, last_run_at, last_success_at, next_run_at,
		       last_status, last_summary, lock_owner, locked_until, created_at, updated_at
		FROM agent_scheduled_jobs
		WHERE site_id = ?
		ORDER BY priority ASC, id ASC`
	rows, err := s.db.QueryContext(ctx, q, siteID)
	if err != nil {
		return nil, fmt.Errorf("list scheduled jobs: %w", err)
	}
	defer rows.Close()
	out := []AgentScheduledJobRecord{}
	for rows.Next() {
		r, err := scanAgentScheduledJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) GetAgentScheduledJob(ctx context.Context, id uint64) (AgentScheduledJobRecord, error) {
	const q = `
		SELECT id, site_id, job_key, display_name, description, cadence, schedule_spec, timezone, is_enabled,
		       priority, timeout_seconds, max_retries, last_run_at, last_success_at, next_run_at,
		       last_status, last_summary, lock_owner, locked_until, created_at, updated_at
		FROM agent_scheduled_jobs WHERE id = ? LIMIT 1`
	return scanAgentScheduledJob(s.db.QueryRowContext(ctx, q, id))
}

func scanAgentScheduledJob(scanner interface{ Scan(...any) error }) (AgentScheduledJobRecord, error) {
	var r AgentScheduledJobRecord
	var lastRun, lastSuccess, lockedUntil sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.SiteID, &r.JobKey, &r.DisplayName, &r.Description, &r.Cadence, &r.ScheduleSpec, &r.Timezone,
		&r.IsEnabled, &r.Priority, &r.TimeoutSeconds, &r.MaxRetries, &lastRun, &lastSuccess, &r.NextRunAt,
		&r.LastStatus, &r.LastSummary, &r.LockOwner, &lockedUntil, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentScheduledJobRecord{}, ErrNotFound
	}
	if err != nil {
		return AgentScheduledJobRecord{}, fmt.Errorf("scan scheduled job: %w", err)
	}
	if lastRun.Valid {
		t := lastRun.Time
		r.LastRunAt = &t
	}
	if lastSuccess.Valid {
		t := lastSuccess.Time
		r.LastSuccessAt = &t
	}
	if lockedUntil.Valid {
		t := lockedUntil.Time
		r.LockedUntil = &t
	}
	return r, nil
}

func (s *MySQLStore) SetAgentJobEnabled(ctx context.Context, id uint64, enabled bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE agent_scheduled_jobs SET is_enabled = ? WHERE id = ?`, enabled, id)
	if err != nil {
		return fmt.Errorf("set job enabled: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *MySQLStore) ClaimDueAgentJobs(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]AgentScheduledJobRecord, error) {
	if limit <= 0 || limit > 10 {
		limit = 3
	}
	nowUTC := now.UTC()
	leaseUntil := nowUTC.Add(lease)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin claim due jobs tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	const selQ = `
		SELECT j.id, j.site_id, j.job_key, j.display_name, j.description, j.cadence, j.schedule_spec, j.timezone, j.is_enabled,
		       j.priority, j.timeout_seconds, j.max_retries, j.last_run_at, j.last_success_at, j.next_run_at,
		       j.last_status, j.last_summary, j.lock_owner, j.locked_until, j.created_at, j.updated_at
		FROM agent_scheduled_jobs j
		INNER JOIN agent_configs c ON c.site_id = j.site_id AND c.enabled = 1
		WHERE j.is_enabled = 1
		  AND j.next_run_at <= ?
		  AND (j.locked_until IS NULL OR j.locked_until < ?)
		ORDER BY j.priority ASC, j.next_run_at ASC
		LIMIT ?
		FOR UPDATE OF j`
	rows, err := tx.QueryContext(ctx, selQ, nowUTC, nowUTC, limit)
	if err != nil {
		return nil, fmt.Errorf("select due agent jobs: %w", err)
	}
	var claimed []AgentScheduledJobRecord
	for rows.Next() {
		r, scanErr := scanAgentScheduledJob(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		claimed = append(claimed, r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range claimed {
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_scheduled_jobs
			SET lock_owner = ?, locked_until = ?, last_status = 'running', last_run_at = ?
			WHERE id = ?`,
			workerID, leaseUntil, nowUTC, claimed[i].ID,
		); err != nil {
			return nil, fmt.Errorf("lock scheduled job: %w", err)
		}
		claimed[i].LockOwner = workerID
		claimed[i].LockedUntil = &leaseUntil
		claimed[i].LastStatus = "running"
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit claim due jobs: %w", err)
	}
	return claimed, nil
}

func (s *MySQLStore) TryLockAgentJobByKey(ctx context.Context, siteID uint64, jobKey, workerID string, lease time.Duration) (AgentScheduledJobRecord, bool, error) {
	nowUTC := time.Now().UTC()
	leaseUntil := nowUTC.Add(lease)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AgentScheduledJobRecord{}, false, err
	}
	defer func() { _ = tx.Rollback() }()

	const selQ = `
		SELECT id, site_id, job_key, display_name, description, cadence, schedule_spec, timezone, is_enabled,
		       priority, timeout_seconds, max_retries, last_run_at, last_success_at, next_run_at,
		       last_status, last_summary, lock_owner, locked_until, created_at, updated_at
		FROM agent_scheduled_jobs
		WHERE site_id = ? AND job_key = ?
		LIMIT 1 FOR UPDATE`
	rec, err := scanAgentScheduledJob(tx.QueryRowContext(ctx, selQ, siteID, jobKey))
	if err != nil {
		return AgentScheduledJobRecord{}, false, err
	}
	if rec.LockedUntil != nil && rec.LockedUntil.After(nowUTC) {
		return rec, false, nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_scheduled_jobs
		SET lock_owner = ?, locked_until = ?, last_status = 'running', last_run_at = ?
		WHERE id = ?`,
		workerID, leaseUntil, nowUTC, rec.ID,
	); err != nil {
		return AgentScheduledJobRecord{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return AgentScheduledJobRecord{}, false, err
	}
	rec.LockOwner = workerID
	rec.LockedUntil = &leaseUntil
	rec.LastStatus = "running"
	return rec, true, nil
}

func (s *MySQLStore) CreateAgentJobExecution(ctx context.Context, in AgentJobExecutionInput) (AgentJobExecutionRecord, error) {
	trig := in.TriggerType
	if trig == "" {
		trig = "scheduled"
	}
	status := in.Status
	if status == "" {
		status = "running"
	}
	att := in.Attempt
	if att == 0 {
		att = 1
	}
	const q = `
		INSERT INTO agent_job_executions
			(job_id, site_id, job_key, trigger_type, status, worker_id, attempt, started_at, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?)`
	res, err := s.db.ExecContext(ctx, q, in.JobID, in.SiteID, truncateStr(in.JobKey, 64), trig, status, truncateStr(in.WorkerID, 128), att, truncateStr(in.Notes, 1024))
	if err != nil {
		return AgentJobExecutionRecord{}, fmt.Errorf("create job execution: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		return AgentJobExecutionRecord{}, fmt.Errorf("invalid job execution id: %d", id)
	}
	const sel = `
		SELECT id, job_id, site_id, job_key, trigger_type, status, worker_id, attempt, started_at,
		       finished_at, duration_ms, COALESCE(CAST(summary_json AS CHAR), ''), notes, error_message, created_at
		FROM agent_job_executions WHERE id = ? LIMIT 1`
	return scanAgentJobExecution(s.db.QueryRowContext(ctx, sel, uint64(id))) // #nosec G115 -- guarded > 0
}

func scanAgentJobExecution(scanner interface{ Scan(...any) error }) (AgentJobExecutionRecord, error) {
	var r AgentJobExecutionRecord
	var fin sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.JobID, &r.SiteID, &r.JobKey, &r.TriggerType, &r.Status, &r.WorkerID,
		&r.Attempt, &r.StartedAt, &fin, &r.DurationMS, &r.SummaryJSON, &r.Notes, &r.ErrorMessage, &r.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentJobExecutionRecord{}, ErrNotFound
	}
	if err != nil {
		return AgentJobExecutionRecord{}, fmt.Errorf("scan job execution: %w", err)
	}
	if fin.Valid {
		t := fin.Time
		r.FinishedAt = &t
	}
	return r, nil
}

func (s *MySQLStore) FinishAgentJobExecution(ctx context.Context, execID, jobID uint64, status string, nextRunAt time.Time, summaryJSON, notes, errMsg string, durationMS uint32) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin finish job exec tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	switch status {
	case "succeeded", "noop", "failed", "skipped_pressure", "cancelled":
	default:
		status = "failed"
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_job_executions
		SET status = ?, finished_at = UTC_TIMESTAMP(6), duration_ms = ?, summary_json = ?, notes = ?, error_message = ?
		WHERE id = ?`,
		status, durationMS, nullableJSON(summaryJSON), truncateStr(notes, 1024), truncateStr(errMsg, 1024), execID,
	); err != nil {
		return fmt.Errorf("update job execution: %w", err)
	}

	summaryShort := truncateStr(notes, 512)
	if errMsg != "" {
		summaryShort = truncateStr(errMsg, 512)
	}
	if status == "succeeded" || status == "noop" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_scheduled_jobs
			SET last_status = ?, last_success_at = UTC_TIMESTAMP(6), next_run_at = ?, last_summary = ?, lock_owner = '', locked_until = NULL
			WHERE id = ?`,
			status, nextRunAt.UTC(), summaryShort, jobID,
		); err != nil {
			return fmt.Errorf("update scheduled job on success: %w", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_scheduled_jobs
			SET last_status = ?, next_run_at = ?, last_summary = ?, lock_owner = '', locked_until = NULL
			WHERE id = ?`,
			status, nextRunAt.UTC(), summaryShort, jobID,
		); err != nil {
			return fmt.Errorf("update scheduled job on failure: %w", err)
		}
	}
	return tx.Commit()
}

func (s *MySQLStore) ListAgentJobExecutions(ctx context.Context, siteID uint64, limit int) ([]AgentJobExecutionRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT id, job_id, site_id, job_key, trigger_type, status, worker_id, attempt, started_at,
		       finished_at, duration_ms, COALESCE(CAST(summary_json AS CHAR), ''), notes, error_message, created_at
		FROM agent_job_executions
		WHERE site_id = ?
		ORDER BY id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list job executions: %w", err)
	}
	defer rows.Close()
	out := []AgentJobExecutionRecord{}
	for rows.Next() {
		r, err := scanAgentJobExecution(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) CreateAgentPlan(ctx context.Context, in AgentPlanInput) (AgentPlanRecord, error) {
	pType := in.PlanType
	if pType == "" {
		pType = "daily"
	}
	gen := in.GeneratedBy
	if gen == "" {
		gen = "deterministic"
	}
	const q = `
		INSERT INTO agent_plans (site_id, plan_type, title, summary, objectives_json, tasks_generated, evidence_snapshot_json, generated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q,
		in.SiteID, pType, truncateStr(in.Title, 255), in.Summary, nullableJSON(in.ObjectivesJSON),
		in.TasksGenerated, nullableJSON(in.EvidenceSnapshotJSON), gen,
	)
	if err != nil {
		return AgentPlanRecord{}, fmt.Errorf("create agent plan: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		return AgentPlanRecord{}, fmt.Errorf("invalid agent plan id: %d", id)
	}
	const sel = `
		SELECT id, site_id, plan_type, title, summary, COALESCE(CAST(objectives_json AS CHAR), ''),
		       tasks_generated, COALESCE(CAST(evidence_snapshot_json AS CHAR), ''), generated_by, status, created_at
		FROM agent_plans WHERE id = ? LIMIT 1`
	var r AgentPlanRecord
	if err := s.db.QueryRowContext(ctx, sel, uint64(id)).Scan( // #nosec G115 -- guarded > 0
		&r.ID, &r.SiteID, &r.PlanType, &r.Title, &r.Summary, &r.ObjectivesJSON,
		&r.TasksGenerated, &r.EvidenceSnapshotJSON, &r.GeneratedBy, &r.Status, &r.CreatedAt,
	); err != nil {
		return AgentPlanRecord{}, fmt.Errorf("load agent plan: %w", err)
	}
	return r, nil
}

func (s *MySQLStore) ListAgentPlans(ctx context.Context, siteID uint64, limit int) ([]AgentPlanRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	const q = `
		SELECT id, site_id, plan_type, title, summary, COALESCE(CAST(objectives_json AS CHAR), ''),
		       tasks_generated, COALESCE(CAST(evidence_snapshot_json AS CHAR), ''), generated_by, status, created_at
		FROM agent_plans WHERE site_id = ? ORDER BY id DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list agent plans: %w", err)
	}
	defer rows.Close()
	out := []AgentPlanRecord{}
	for rows.Next() {
		var r AgentPlanRecord
		if err := rows.Scan(
			&r.ID, &r.SiteID, &r.PlanType, &r.Title, &r.Summary, &r.ObjectivesJSON,
			&r.TasksGenerated, &r.EvidenceSnapshotJSON, &r.GeneratedBy, &r.Status, &r.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan agent plan: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) EnqueueAgentTask(ctx context.Context, in AgentTaskInput) (AgentTaskRecord, bool, error) {
	status := in.Status
	if status == "" {
		status = "queued"
	}
	maxAtt := in.MaxAttempts
	if maxAtt == 0 {
		maxAtt = 3
	}
	src := in.SourceType
	if src == "" {
		src = "planner"
	}
	sev := in.Severity
	if sev == "" {
		sev = "medium"
	}
	eff := in.EstimatedEffort
	if eff == "" {
		eff = "low"
	}
	risk := in.RiskLevel
	if risk == "" {
		risk = "low"
	}

	const q = `
		INSERT IGNORE INTO agent_tasks
			(site_id, plan_id, idempotency_key, source_type, source_ref_id, action_category, title, description,
			 evidence, observed_facts_json, calculated_metrics_json, heuristic_notes, ai_suggestion,
			 affected_urls_json, expected_benefit, confidence, severity, priority_score, estimated_effort,
			 risk_level, required_permission, proposed_action_json, validation_criteria_json, rollback_plan,
			 status, max_attempts, next_attempt_at, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?)`
	res, err := s.db.ExecContext(ctx, q,
		in.SiteID, in.PlanID, truncateStr(in.IdempotencyKey, 64), src, in.SourceRefID,
		truncateStr(in.ActionCategory, 64), truncateStr(in.Title, 255), in.Description, in.Evidence,
		nullableJSON(in.ObservedFactsJSON), nullableJSON(in.CalculatedMetricsJSON), in.HeuristicNotes, in.AISuggestion,
		nullableJSON(in.AffectedURLsJSON), truncateStr(in.ExpectedBenefit, 512), in.Confidence, sev, in.PriorityScore, eff,
		risk, truncateStr(in.RequiredPermission, 64), nullableJSON(in.ProposedActionJSON), nullableJSON(in.ValidationCriteriaJSON),
		truncateStr(in.RollbackPlan, 1024), status, maxAtt, in.CreatedBy,
	)
	if err != nil {
		return AgentTaskRecord{}, false, fmt.Errorf("enqueue agent task: %w", err)
	}
	affected, _ := res.RowsAffected()
	created := affected > 0

	const sel = `
		SELECT id, site_id, plan_id, idempotency_key, source_type, source_ref_id, action_category, title, description,
		       evidence, COALESCE(CAST(observed_facts_json AS CHAR), ''), COALESCE(CAST(calculated_metrics_json AS CHAR), ''),
		       COALESCE(heuristic_notes, ''), COALESCE(ai_suggestion, ''), COALESCE(CAST(affected_urls_json AS CHAR), ''),
		       expected_benefit, confidence, severity, priority_score, estimated_effort, risk_level, required_permission,
		       COALESCE(CAST(proposed_action_json AS CHAR), ''), COALESCE(CAST(validation_criteria_json AS CHAR), ''),
		       rollback_plan, status, attempt_count, max_attempts, next_attempt_at, lock_owner_alias, locked_until,
		       last_error, created_by, started_at, completed_at, created_at, updated_at
		FROM (SELECT t.*, t.locked_by AS lock_owner_alias FROM agent_tasks t WHERE t.site_id = ? AND t.idempotency_key = ? LIMIT 1) x`
	rec, err := scanAgentTask(s.db.QueryRowContext(ctx, sel, in.SiteID, truncateStr(in.IdempotencyKey, 64)))
	return rec, created, err
}

func scanAgentTask(scanner interface{ Scan(...any) error }) (AgentTaskRecord, error) {
	var r AgentTaskRecord
	var planID, sourceRefID, createdBy sql.NullInt64
	var lockedUntil, startedAt, completedAt sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.SiteID, &planID, &r.IdempotencyKey, &r.SourceType, &sourceRefID, &r.ActionCategory, &r.Title,
		&r.Description, &r.Evidence, &r.ObservedFactsJSON, &r.CalculatedMetricsJSON, &r.HeuristicNotes,
		&r.AISuggestion, &r.AffectedURLsJSON, &r.ExpectedBenefit, &r.Confidence, &r.Severity, &r.PriorityScore,
		&r.EstimatedEffort, &r.RiskLevel, &r.RequiredPermission, &r.ProposedActionJSON, &r.ValidationCriteriaJSON,
		&r.RollbackPlan, &r.Status, &r.AttemptCount, &r.MaxAttempts, &r.NextAttemptAt, &r.LockedBy,
		&lockedUntil, &r.LastError, &createdBy, &startedAt, &completedAt, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentTaskRecord{}, ErrNotFound
	}
	if err != nil {
		return AgentTaskRecord{}, fmt.Errorf("scan agent task: %w", err)
	}
	if planID.Valid && planID.Int64 > 0 {
		v := uint64(planID.Int64) // #nosec G115 -- guarded > 0
		r.PlanID = &v
	}
	if sourceRefID.Valid && sourceRefID.Int64 > 0 {
		v := uint64(sourceRefID.Int64) // #nosec G115 -- guarded > 0
		r.SourceRefID = &v
	}
	if createdBy.Valid && createdBy.Int64 > 0 {
		v := uint64(createdBy.Int64) // #nosec G115 -- guarded > 0
		r.CreatedBy = &v
	}
	if lockedUntil.Valid {
		t := lockedUntil.Time
		r.LockedUntil = &t
	}
	if startedAt.Valid {
		t := startedAt.Time
		r.StartedAt = &t
	}
	if completedAt.Valid {
		t := completedAt.Time
		r.CompletedAt = &t
	}
	return r, nil
}

const agentTaskSelectCols = `
	id, site_id, plan_id, idempotency_key, source_type, source_ref_id, action_category, title, description,
	evidence, COALESCE(CAST(observed_facts_json AS CHAR), ''), COALESCE(CAST(calculated_metrics_json AS CHAR), ''),
	COALESCE(heuristic_notes, ''), COALESCE(ai_suggestion, ''), COALESCE(CAST(affected_urls_json AS CHAR), ''),
	expected_benefit, confidence, severity, priority_score, estimated_effort, risk_level, required_permission,
	COALESCE(CAST(proposed_action_json AS CHAR), ''), COALESCE(CAST(validation_criteria_json AS CHAR), ''),
	rollback_plan, status, attempt_count, max_attempts, next_attempt_at, locked_by, locked_until,
	last_error, created_by, started_at, completed_at, created_at, updated_at`

func (s *MySQLStore) ClaimDueAgentTasks(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]AgentTaskRecord, error) {
	if limit <= 0 || limit > 10 {
		limit = 2
	}
	nowUTC := now.UTC()
	leaseUntil := nowUTC.Add(lease)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin claim tasks tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := `SELECT ` + agentTaskSelectCols + `
		FROM agent_tasks
		WHERE status IN ('queued', 'approved')
		  AND next_attempt_at <= ?
		  AND (locked_until IS NULL OR locked_until < ?)
		  AND attempt_count < max_attempts
		ORDER BY priority_score DESC, id ASC
		LIMIT ?
		FOR UPDATE`
	rows, err := tx.QueryContext(ctx, q, nowUTC, nowUTC, limit)
	if err != nil {
		return nil, fmt.Errorf("select due tasks: %w", err)
	}
	var out []AgentTaskRecord
	for rows.Next() {
		r, scanErr := scanAgentTask(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		out = append(out, r)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range out {
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_tasks
			SET status = 'running', locked_by = ?, locked_until = ?, attempt_count = attempt_count + 1,
			    started_at = COALESCE(started_at, UTC_TIMESTAMP(6))
			WHERE id = ?`,
			workerID, leaseUntil, out[i].ID,
		); err != nil {
			return nil, fmt.Errorf("claim task lock: %w", err)
		}
		out[i].PreClaimStatus = out[i].Status
		out[i].Status = "running"
		out[i].LockedBy = workerID
		out[i].LockedUntil = &leaseUntil
		out[i].AttemptCount++
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit claim tasks: %w", err)
	}
	return out, nil
}

func (s *MySQLStore) RecoverExpiredAgentLocks(ctx context.Context, now time.Time) (int64, error) {
	nowUTC := now.UTC()
	var totalRecovered int64

	res1, err := s.db.ExecContext(ctx, `
		UPDATE agent_tasks t
		LEFT JOIN agent_approvals a ON a.task_id = t.id AND a.status = 'approved'
		SET t.status = IF(a.id IS NOT NULL, 'approved', 'queued'),
		    t.locked_by = '',
		    t.locked_until = NULL,
		    t.last_error = 'recovered after expired worker lease'
		WHERE t.status = 'running' AND (t.locked_until IS NULL OR t.locked_until < ?)`, nowUTC)
	if err != nil {
		return 0, fmt.Errorf("recover expired task locks: %w", err)
	}
	if n, err := res1.RowsAffected(); err == nil {
		totalRecovered += n
	}

	// Normalize any unattempted tasks whose default timestamp came from a non-UTC server clock.
	_, _ = s.db.ExecContext(ctx, `
		UPDATE agent_tasks
		SET next_attempt_at = ?
		WHERE attempt_count = 0 AND status IN ('queued', 'approved') AND next_attempt_at > ?`,
		nowUTC, nowUTC)

	res2, err := s.db.ExecContext(ctx, `
		UPDATE agent_scheduled_jobs
		SET last_status = 'failed', lock_owner = '', locked_until = NULL, last_summary = 'recovered stale job lock after restart'
		WHERE last_status = 'running' AND (locked_until IS NULL OR locked_until < ?)`, nowUTC)
	if err != nil {
		return totalRecovered, fmt.Errorf("recover expired job locks: %w", err)
	}
	if n, err := res2.RowsAffected(); err == nil {
		totalRecovered += n
	}

	_, _ = s.db.ExecContext(ctx, `
		UPDATE agent_job_executions
		SET status = 'failed', finished_at = UTC_TIMESTAMP(6), error_message = 'interrupted by worker restart'
		WHERE status = 'running' AND started_at < DATE_SUB(?, INTERVAL 15 MINUTE)`, nowUTC)

	return totalRecovered, nil
}

func (s *MySQLStore) ListAgentTasks(ctx context.Context, filter AgentTaskFilter) ([]AgentTaskRecord, int64, error) {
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
	if filter.Status != "" {
		where += ` AND status = ?`
		args = append(args, filter.Status)
	}
	if filter.RiskLevel != "" {
		where += ` AND risk_level = ?`
		args = append(args, filter.RiskLevel)
	}

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_tasks WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count agent tasks: %w", err)
	}

	q := `SELECT ` + agentTaskSelectCols + `
		FROM agent_tasks
		WHERE ` + where + `
		ORDER BY FIELD(status, 'awaiting_approval', 'approved', 'running', 'queued', 'pending', 'deferred', 'failed', 'completed', 'rejected', 'cancelled', 'rolled_back'),
		         priority_score DESC, id DESC
		LIMIT ? OFFSET ?`
	qArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, q, qArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list agent tasks: %w", err)
	}
	defer rows.Close()
	out := []AgentTaskRecord{}
	for rows.Next() {
		r, scanErr := scanAgentTask(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

func (s *MySQLStore) GetAgentTaskByID(ctx context.Context, id uint64) (AgentTaskRecord, error) {
	q := `SELECT ` + agentTaskSelectCols + ` FROM agent_tasks WHERE id = ? LIMIT 1`
	return scanAgentTask(s.db.QueryRowContext(ctx, q, id))
}

func (s *MySQLStore) HasRecentTaskByIdempotency(ctx context.Context, siteID uint64, key string, cooldown time.Duration) (bool, string, error) {
	var status string
	var updatedAt time.Time
	err := s.db.QueryRowContext(ctx, `
		SELECT status, updated_at FROM agent_tasks WHERE site_id = ? AND idempotency_key = ? LIMIT 1`,
		siteID, truncateStr(key, 64),
	).Scan(&status, &updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", fmt.Errorf("check recent task idempotency: %w", err)
	}
	switch status {
	case "pending", "awaiting_approval", "approved", "queued", "running", "verifying":
		return true, status, nil
	case "completed", "rejected":
		if time.Since(updatedAt) < cooldown {
			return true, status, nil
		}
	}
	return false, status, nil
}

func (s *MySQLStore) RecordTaskAttemptStart(ctx context.Context, taskID uint64, attempt uint8, workerID string) (uint64, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO agent_task_attempts (task_id, attempt_number, worker_id, status, started_at)
		VALUES (?, ?, ?, 'running', UTC_TIMESTAMP(6))`,
		taskID, attempt, truncateStr(workerID, 128),
	)
	if err != nil {
		return 0, fmt.Errorf("record task attempt start: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid task attempt id: %d", id)
	}
	return uint64(id), nil // #nosec G115 -- guarded > 0
}

func (s *MySQLStore) FinishTaskAttemptAndUpdateTask(ctx context.Context, attemptID, taskID uint64, attemptStatus, taskStatus string, backoffSec uint32, nextAttempt *time.Time, errMsg, detailsJSON string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin finish task attempt tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_task_attempts
		SET status = ?, backoff_seconds = ?, error_message = ?, details_json = ?, finished_at = UTC_TIMESTAMP(6)
		WHERE id = ?`,
		attemptStatus, backoffSec, truncateStr(errMsg, 1024), nullableJSON(detailsJSON), attemptID,
	); err != nil {
		return fmt.Errorf("finish task attempt: %w", err)
	}

	nextAt := sql.NullTime{}
	if nextAttempt != nil {
		nextAt = sql.NullTime{Time: nextAttempt.UTC(), Valid: true}
	}
	completedAt := sql.NullTime{}
	if taskStatus == "completed" {
		completedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_tasks
		SET status = ?, locked_by = '', locked_until = NULL,
		    next_attempt_at = COALESCE(?, next_attempt_at),
		    last_error = ?,
		    completed_at = COALESCE(?, completed_at)
		WHERE id = ?`,
		taskStatus, nextAt, truncateStr(errMsg, 1024), completedAt, taskID,
	); err != nil {
		return fmt.Errorf("update task after attempt: %w", err)
	}
	return tx.Commit()
}

func (s *MySQLStore) UpdateAgentTaskStatus(ctx context.Context, taskID uint64, status, lastError string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE agent_tasks SET status = ?, locked_by = '', locked_until = NULL, last_error = ? WHERE id = ?`,
		status, truncateStr(lastError, 1024), taskID,
	)
	if err != nil {
		return fmt.Errorf("update agent task status: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// ReleaseTaskBackToQueue returns a claimed task to its pre-claim status without burning a retry attempt.
func (s *MySQLStore) ReleaseTaskBackToQueue(ctx context.Context, taskID uint64, status string, delay time.Duration, reason string) error {
	if status != "approved" {
		status = "queued"
	}
	delaySec := int(delay.Seconds())
	if delaySec < 5 {
		delaySec = 5
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE agent_tasks
		SET status = ?, locked_by = '', locked_until = NULL,
		    attempt_count = GREATEST(attempt_count - 1, 0),
		    next_attempt_at = DATE_ADD(UTC_TIMESTAMP(6), INTERVAL ? SECOND),
		    last_error = ?
		WHERE id = ?`,
		status, delaySec, truncateStr(reason, 1024), taskID,
	)
	if err != nil {
		return fmt.Errorf("release agent task back to queue: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *MySQLStore) ListAgentTaskAttempts(ctx context.Context, taskID uint64) ([]AgentTaskAttemptRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, task_id, attempt_number, worker_id, status, backoff_seconds, error_message,
		       COALESCE(CAST(details_json AS CHAR), ''), started_at, finished_at
		FROM agent_task_attempts WHERE task_id = ? ORDER BY attempt_number DESC`, taskID)
	if err != nil {
		return nil, fmt.Errorf("list task attempts: %w", err)
	}
	defer rows.Close()
	out := []AgentTaskAttemptRecord{}
	for rows.Next() {
		var r AgentTaskAttemptRecord
		var fin sql.NullTime
		if err := rows.Scan(
			&r.ID, &r.TaskID, &r.AttemptNumber, &r.WorkerID, &r.Status, &r.BackoffSeconds,
			&r.ErrorMessage, &r.DetailsJSON, &r.StartedAt, &fin,
		); err != nil {
			return nil, fmt.Errorf("scan task attempt: %w", err)
		}
		if fin.Valid {
			t := fin.Time
			r.FinishedAt = &t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) CreateAgentApproval(ctx context.Context, in AgentApprovalInput) (AgentApprovalRecord, error) {
	const q = `
		INSERT INTO agent_approvals
			(site_id, task_id, approval_nonce, title, risk_level, action_category, evidence,
			 proposed_diff, expected_impact, rollback_plan, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	var exp sql.NullTime
	if in.ExpiresAt != nil {
		exp = sql.NullTime{Time: in.ExpiresAt.UTC(), Valid: true}
	}
	res, err := s.db.ExecContext(ctx, q,
		in.SiteID, in.TaskID, truncateStr(in.ApprovalNonce, 64), truncateStr(in.Title, 255),
		in.RiskLevel, truncateStr(in.ActionCategory, 64), in.Evidence, in.ProposedDiff,
		truncateStr(in.ExpectedImpact, 512), truncateStr(in.RollbackPlan, 1024), exp,
	)
	if err != nil {
		return AgentApprovalRecord{}, fmt.Errorf("create agent approval: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		return AgentApprovalRecord{}, fmt.Errorf("invalid approval id: %d", id)
	}
	return s.GetAgentApprovalByID(ctx, uint64(id)) // #nosec G115 -- guarded > 0
}

func (s *MySQLStore) GetAgentApprovalByID(ctx context.Context, id uint64) (AgentApprovalRecord, error) {
	const q = `
		SELECT id, site_id, task_id, approval_nonce, title, risk_level, action_category, evidence,
		       COALESCE(proposed_diff, ''), expected_impact, rollback_plan, status, requested_at,
		       decided_by, decision_note, decided_at, expires_at
		FROM agent_approvals WHERE id = ? LIMIT 1`
	return scanAgentApproval(s.db.QueryRowContext(ctx, q, id))
}

func scanAgentApproval(scanner interface{ Scan(...any) error }) (AgentApprovalRecord, error) {
	var r AgentApprovalRecord
	var decidedBy sql.NullInt64
	var decidedAt, expiresAt sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.SiteID, &r.TaskID, &r.ApprovalNonce, &r.Title, &r.RiskLevel, &r.ActionCategory,
		&r.Evidence, &r.ProposedDiff, &r.ExpectedImpact, &r.RollbackPlan, &r.Status, &r.RequestedAt,
		&decidedBy, &r.DecisionNote, &decidedAt, &expiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentApprovalRecord{}, ErrNotFound
	}
	if err != nil {
		return AgentApprovalRecord{}, fmt.Errorf("scan agent approval: %w", err)
	}
	if decidedBy.Valid && decidedBy.Int64 > 0 {
		v := uint64(decidedBy.Int64) // #nosec G115 -- guarded > 0
		r.DecidedBy = &v
	}
	if decidedAt.Valid {
		t := decidedAt.Time
		r.DecidedAt = &t
	}
	if expiresAt.Valid {
		t := expiresAt.Time
		r.ExpiresAt = &t
	}
	return r, nil
}

func (s *MySQLStore) ListAgentApprovals(ctx context.Context, siteID uint64, status string, limit int) ([]AgentApprovalRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	where := `site_id = ?`
	args := []any{siteID}
	if status != "" {
		where += ` AND status = ?`
		args = append(args, status)
	}
	args = append(args, limit)
	q := `
		SELECT id, site_id, task_id, approval_nonce, title, risk_level, action_category, evidence,
		       COALESCE(proposed_diff, ''), expected_impact, rollback_plan, status, requested_at,
		       decided_by, decision_note, decided_at, expires_at
		FROM agent_approvals
		WHERE ` + where + `
		ORDER BY FIELD(status, 'pending', 'approved', 'consumed', 'rejected', 'expired'), id DESC
		LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("list agent approvals: %w", err)
	}
	defer rows.Close()
	out := []AgentApprovalRecord{}
	for rows.Next() {
		r, err := scanAgentApproval(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) DecideAgentApproval(ctx context.Context, id uint64, approved bool, userID uint64, note string) (AgentApprovalRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return AgentApprovalRecord{}, fmt.Errorf("begin decide approval tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	rec, err := scanAgentApproval(tx.QueryRowContext(ctx, `
		SELECT id, site_id, task_id, approval_nonce, title, risk_level, action_category, evidence,
		       COALESCE(proposed_diff, ''), expected_impact, rollback_plan, status, requested_at,
		       decided_by, decision_note, decided_at, expires_at
		FROM agent_approvals WHERE id = ? LIMIT 1 FOR UPDATE`, id))
	if err != nil {
		return AgentApprovalRecord{}, err
	}
	if rec.Status != "pending" {
		return AgentApprovalRecord{}, fmt.Errorf("%w: approval already finalized (%s)", ErrConflict, rec.Status)
	}
	if rec.ExpiresAt != nil && rec.ExpiresAt.Before(time.Now().UTC()) {
		_, _ = tx.ExecContext(ctx, `UPDATE agent_approvals SET status = 'expired' WHERE id = ?`, id)
		_ = tx.Commit()
		return AgentApprovalRecord{}, fmt.Errorf("%w: approval request expired", ErrConflict)
	}

	newStatus := "rejected"
	taskStatus := "rejected"
	if approved {
		newStatus = "approved"
		taskStatus = "approved"
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE agent_approvals
		SET status = ?, decided_by = ?, decision_note = ?, decided_at = UTC_TIMESTAMP(6)
		WHERE id = ? AND status = 'pending'`,
		newStatus, userID, truncateStr(note, 1024), id,
	)
	if err != nil {
		return AgentApprovalRecord{}, fmt.Errorf("update approval decision: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return AgentApprovalRecord{}, fmt.Errorf("%w: concurrent decision detected", ErrConflict)
	}
	if approved {
		if _, err := tx.ExecContext(ctx, `
			UPDATE agent_tasks
			SET status = ?, attempt_count = 0, locked_by = '', locked_until = NULL, last_error = '', next_attempt_at = UTC_TIMESTAMP(6)
			WHERE id = ?`, taskStatus, rec.TaskID); err != nil {
			return AgentApprovalRecord{}, fmt.Errorf("update task after approval: %w", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE agent_tasks SET status = ?, next_attempt_at = UTC_TIMESTAMP(6) WHERE id = ?`, taskStatus, rec.TaskID); err != nil {
			return AgentApprovalRecord{}, fmt.Errorf("update task after rejection: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return AgentApprovalRecord{}, fmt.Errorf("commit approval decision: %w", err)
	}
	return s.GetAgentApprovalByID(ctx, id)
}

func (s *MySQLStore) ConsumeApprovedNonce(ctx context.Context, approvalID uint64, nonce string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE agent_approvals
		SET status = 'consumed'
		WHERE id = ? AND approval_nonce = ? AND status = 'approved'
		  AND (expires_at IS NULL OR expires_at >= UTC_TIMESTAMP(6))`,
		approvalID, truncateStr(nonce, 64),
	)
	if err != nil {
		return false, fmt.Errorf("consume approval nonce: %w", err)
	}
	affected, _ := res.RowsAffected()
	return affected == 1, nil
}

func (s *MySQLStore) InsertAgentDecision(ctx context.Context, in AgentDecisionInput) error {
	actorType := in.ActorType
	if actorType == "" {
		actorType = "agent"
	}
	risk := in.RiskLevel
	if risk == "" {
		risk = "none"
	}
	const q = `
		INSERT INTO agent_decisions
			(site_id, task_id, job_execution_id, decision_type, outcome, rationale,
			 observed_facts_json, calculated_metrics_json, heuristic_inputs_json, ai_inputs_json,
			 policy_rule, risk_level, actor_type, actor_user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if _, err := s.db.ExecContext(ctx, q,
		in.SiteID, in.TaskID, in.JobExecutionID, truncateStr(in.DecisionType, 64), truncateStr(in.Outcome, 64),
		in.Rationale, nullableJSON(in.ObservedFactsJSON), nullableJSON(in.CalculatedMetricsJSON),
		nullableJSON(in.HeuristicInputsJSON), nullableJSON(in.AIInputsJSON),
		truncateStr(in.PolicyRule, 128), risk, actorType, in.ActorUserID,
	); err != nil {
		return fmt.Errorf("insert agent decision: %w", err)
	}
	return nil
}

func (s *MySQLStore) ListAgentDecisions(ctx context.Context, siteID uint64, limit int) ([]AgentDecisionRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT id, site_id, task_id, job_execution_id, decision_type, outcome, rationale,
		       COALESCE(CAST(observed_facts_json AS CHAR), ''),
		       COALESCE(CAST(calculated_metrics_json AS CHAR), ''),
		       COALESCE(CAST(heuristic_inputs_json AS CHAR), ''),
		       COALESCE(CAST(ai_inputs_json AS CHAR), ''),
		       policy_rule, risk_level, actor_type, actor_user_id, created_at
		FROM agent_decisions
		WHERE site_id = ?
		ORDER BY id DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list agent decisions: %w", err)
	}
	defer rows.Close()
	out := []AgentDecisionRecord{}
	for rows.Next() {
		var r AgentDecisionRecord
		var taskID, execID, actorID sql.NullInt64
		if err := rows.Scan(
			&r.ID, &r.SiteID, &taskID, &execID, &r.DecisionType, &r.Outcome, &r.Rationale,
			&r.ObservedFactsJSON, &r.CalculatedMetricsJSON, &r.HeuristicInputsJSON, &r.AIInputsJSON,
			&r.PolicyRule, &r.RiskLevel, &r.ActorType, &actorID, &r.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan agent decision: %w", err)
		}
		if taskID.Valid && taskID.Int64 > 0 {
			v := uint64(taskID.Int64) // #nosec G115 -- guarded > 0
			r.TaskID = &v
		}
		if execID.Valid && execID.Int64 > 0 {
			v := uint64(execID.Int64) // #nosec G115 -- guarded > 0
			r.JobExecutionID = &v
		}
		if actorID.Valid && actorID.Int64 > 0 {
			v := uint64(actorID.Int64) // #nosec G115 -- guarded > 0
			r.ActorUserID = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) CreateGitHubChange(ctx context.Context, in GitHubChangeInput) (GitHubChangeRecord, error) {
	ci := in.CIStatus
	if ci == "" {
		ci = "not_run"
	}
	dep := in.DeploymentStatus
	if dep == "" {
		dep = "dry_run"
	}
	var verAt sql.NullTime
	if in.VerifiedAt != nil {
		verAt = sql.NullTime{Time: in.VerifiedAt.UTC(), Valid: true}
	}
	const q = `
		INSERT INTO agent_github_changes
			(site_id, task_id, approval_id, repo_owner, repo_name, base_branch, branch_name, commit_sha, merged_commit_sha,
			 rollback_commit_sha, pr_number, pr_url, changed_files_json, diff_summary, validation_output,
			 reviewer_model, reviewer_verdict, reviewer_notes,
			 ci_status, deployment_status, verification_notes, before_snapshot_json, after_snapshot_json, verified_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	res, err := s.db.ExecContext(ctx, q,
		in.SiteID, in.TaskID, in.ApprovalID, truncateStr(in.RepoOwner, 128), truncateStr(in.RepoName, 128),
		truncateStr(in.BaseBranch, 128), truncateStr(in.BranchName, 255), truncateStr(in.CommitSHA, 64), truncateStr(in.MergedCommitSHA, 64),
		truncateStr(in.RollbackCommitSHA, 64), in.PRNumber, truncateStr(in.PRURL, 512),
		nullableJSON(in.ChangedFilesJSON), in.DiffSummary, in.ValidationOutput,
		truncateStr(in.ReviewerModel, 128), truncateStr(in.ReviewerVerdict, 32), in.ReviewerNotes,
		ci, dep, truncateStr(in.VerificationNotes, 1024),
		nullableJSON(in.BeforeSnapshotJSON), nullableJSON(in.AfterSnapshotJSON), verAt,
	)
	if err != nil {
		return GitHubChangeRecord{}, fmt.Errorf("create github change: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		return GitHubChangeRecord{}, fmt.Errorf("invalid github change id: %d", id)
	}
	const sel = `
		SELECT id, site_id, task_id, approval_id, repo_owner, repo_name, base_branch, branch_name, commit_sha, merged_commit_sha,
		       rollback_commit_sha, pr_number, pr_url, COALESCE(CAST(changed_files_json AS CHAR), ''),
		       COALESCE(diff_summary, ''), COALESCE(validation_output, ''),
		       reviewer_model, reviewer_verdict, COALESCE(reviewer_notes, ''),
		       ci_status, deployment_status,
		       verification_notes, COALESCE(CAST(before_snapshot_json AS CHAR), ''),
		       COALESCE(CAST(after_snapshot_json AS CHAR), ''), verified_at, created_at, updated_at
		FROM agent_github_changes WHERE id = ? LIMIT 1`
	return scanGitHubChange(s.db.QueryRowContext(ctx, sel, uint64(id))) // #nosec G115 -- guarded > 0
}

func scanGitHubChange(scanner interface{ Scan(...any) error }) (GitHubChangeRecord, error) {
	var r GitHubChangeRecord
	var taskID, approvalID, prNum sql.NullInt64
	var verifiedAt sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.SiteID, &taskID, &approvalID, &r.RepoOwner, &r.RepoName, &r.BaseBranch, &r.BranchName,
		&r.CommitSHA, &r.MergedCommitSHA, &r.RollbackCommitSHA, &prNum, &r.PRURL, &r.ChangedFilesJSON, &r.DiffSummary,
		&r.ValidationOutput, &r.ReviewerModel, &r.ReviewerVerdict, &r.ReviewerNotes,
		&r.CIStatus, &r.DeploymentStatus, &r.VerificationNotes, &r.BeforeSnapshotJSON,
		&r.AfterSnapshotJSON, &verifiedAt, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return GitHubChangeRecord{}, ErrNotFound
	}
	if err != nil {
		return GitHubChangeRecord{}, fmt.Errorf("scan github change: %w", err)
	}
	if taskID.Valid && taskID.Int64 > 0 {
		v := uint64(taskID.Int64) // #nosec G115 -- guarded > 0
		r.TaskID = &v
	}
	if approvalID.Valid && approvalID.Int64 > 0 {
		v := uint64(approvalID.Int64) // #nosec G115 -- guarded > 0
		r.ApprovalID = &v
	}
	if prNum.Valid && prNum.Int64 > 0 {
		v := uint32(prNum.Int64) // #nosec G115 -- guarded > 0 bounded PR number
		r.PRNumber = &v
	}
	if verifiedAt.Valid {
		t := verifiedAt.Time
		r.VerifiedAt = &t
	}
	return r, nil
}

func (s *MySQLStore) UpdateGitHubChangeVerification(ctx context.Context, id uint64, ciStatus, deployStatus, notes, afterSnapshotJSON string, verifiedAt *time.Time) error {
	var ver sql.NullTime
	if verifiedAt != nil {
		ver = sql.NullTime{Time: verifiedAt.UTC(), Valid: true}
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE agent_github_changes
		SET ci_status = ?, deployment_status = ?, verification_notes = ?,
		    after_snapshot_json = COALESCE(?, after_snapshot_json),
		    verified_at = COALESCE(?, verified_at)
		WHERE id = ?`,
		ciStatus, deployStatus, truncateStr(notes, 1024), nullableJSON(afterSnapshotJSON), ver, id,
	)
	if err != nil {
		return fmt.Errorf("update github change verification: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *MySQLStore) UpdateGitHubChangeMerged(ctx context.Context, id uint64, mergedSHA, deployStatus, notes string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE agent_github_changes
		SET merged_commit_sha = ?, deployment_status = ?, verification_notes = ?
		WHERE id = ?`,
		truncateStr(mergedSHA, 64), deployStatus, truncateStr(notes, 1024), id,
	)
	if err != nil {
		return fmt.Errorf("update github change merged: %w", err)
	}
	return nil
}

func (s *MySQLStore) ListGitHubChanges(ctx context.Context, siteID uint64, limit int) ([]GitHubChangeRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	const q = `
		SELECT id, site_id, task_id, approval_id, repo_owner, repo_name, base_branch, branch_name, commit_sha, merged_commit_sha,
		       rollback_commit_sha, pr_number, pr_url, COALESCE(CAST(changed_files_json AS CHAR), ''),
		       COALESCE(diff_summary, ''), COALESCE(validation_output, ''),
		       reviewer_model, reviewer_verdict, COALESCE(reviewer_notes, ''),
		       ci_status, deployment_status,
		       verification_notes, COALESCE(CAST(before_snapshot_json AS CHAR), ''),
		       COALESCE(CAST(after_snapshot_json AS CHAR), ''), verified_at, created_at, updated_at
		FROM agent_github_changes WHERE site_id = ? ORDER BY id DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list github changes: %w", err)
	}
	defer rows.Close()
	out := []GitHubChangeRecord{}
	for rows.Next() {
		r, err := scanGitHubChange(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) CountRecentGitHubChanges(ctx context.Context, siteID uint64, since time.Time) (int64, error) {
	var cnt int64
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM agent_github_changes
		WHERE site_id = ? AND deployment_status IN ('pending', 'merged_deploying', 'verified', 'attention_required') AND created_at >= ?`,
		siteID, since.UTC(),
	).Scan(&cnt)
	return cnt, err
}

func (s *MySQLStore) CreateChangeImpact(ctx context.Context, in ChangeImpactInput) (ChangeImpactRecord, error) {
	days := in.EvaluationWindowDays
	if days == 0 {
		days = 7
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO agent_change_impacts (site_id, change_id, task_id, target_url, evaluation_window_days, baseline_snapshot_json, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		in.SiteID, in.ChangeID, in.TaskID, truncateStr(in.TargetURL, 2048), days,
		nullableJSON(in.BaselineSnapshotJSON), truncateStr(in.Notes, 1024),
	)
	if err != nil {
		return ChangeImpactRecord{}, fmt.Errorf("create change impact: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 0 {
		return ChangeImpactRecord{}, fmt.Errorf("invalid change impact id: %d", id)
	}
	const sel = `
		SELECT id, site_id, change_id, task_id, target_url, evaluation_window_days,
		       COALESCE(CAST(baseline_snapshot_json AS CHAR), ''),
		       COALESCE(CAST(observed_snapshot_json AS CHAR), ''),
		       COALESCE(CAST(gsc_before_json AS CHAR), ''),
		       COALESCE(CAST(gsc_after_json AS CHAR), ''),
		       regression_detected, outcome, notes, evaluated_at, created_at
		FROM agent_change_impacts WHERE id = ? LIMIT 1`
	return scanChangeImpact(s.db.QueryRowContext(ctx, sel, uint64(id))) // #nosec G115 -- guarded > 0
}

func scanChangeImpact(scanner interface{ Scan(...any) error }) (ChangeImpactRecord, error) {
	var r ChangeImpactRecord
	var taskID sql.NullInt64
	var evalAt sql.NullTime
	err := scanner.Scan(
		&r.ID, &r.SiteID, &r.ChangeID, &taskID, &r.TargetURL, &r.EvaluationWindowDays,
		&r.BaselineSnapshotJSON, &r.ObservedSnapshotJSON, &r.GSCBeforeJSON, &r.GSCAfterJSON,
		&r.RegressionDetected, &r.Outcome, &r.Notes, &evalAt, &r.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return ChangeImpactRecord{}, ErrNotFound
	}
	if err != nil {
		return ChangeImpactRecord{}, fmt.Errorf("scan change impact: %w", err)
	}
	if taskID.Valid && taskID.Int64 > 0 {
		v := uint64(taskID.Int64) // #nosec G115 -- guarded > 0
		r.TaskID = &v
	}
	if evalAt.Valid {
		t := evalAt.Time
		r.EvaluatedAt = &t
	}
	return r, nil
}

func (s *MySQLStore) ListChangeImpacts(ctx context.Context, siteID uint64, limit int) ([]ChangeImpactRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	const q = `
		SELECT id, site_id, change_id, task_id, target_url, evaluation_window_days,
		       COALESCE(CAST(baseline_snapshot_json AS CHAR), ''),
		       COALESCE(CAST(observed_snapshot_json AS CHAR), ''),
		       COALESCE(CAST(gsc_before_json AS CHAR), ''),
		       COALESCE(CAST(gsc_after_json AS CHAR), ''),
		       regression_detected, outcome, notes, evaluated_at, created_at
		FROM agent_change_impacts WHERE site_id = ? ORDER BY id DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, siteID, limit)
	if err != nil {
		return nil, fmt.Errorf("list change impacts: %w", err)
	}
	defer rows.Close()
	out := []ChangeImpactRecord{}
	for rows.Next() {
		r, err := scanChangeImpact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpdateChangeImpactEvaluation(ctx context.Context, id uint64, observedJSON, gscBeforeJSON, gscAfterJSON string, regressed bool, outcome, notes string) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE agent_change_impacts
		SET observed_snapshot_json = ?, gsc_before_json = ?, gsc_after_json = ?,
		    regression_detected = ?, outcome = ?, notes = ?, evaluated_at = UTC_TIMESTAMP(6)
		WHERE id = ?`,
		nullableJSON(observedJSON), nullableJSON(gscBeforeJSON), nullableJSON(gscAfterJSON),
		regressed, outcome, truncateStr(notes, 1024), id,
	); err != nil {
		return fmt.Errorf("update change impact: %w", err)
	}
	return nil
}

func (s *MySQLStore) RecordLLMUsage(ctx context.Context, in LLMUsageInput) error {
	dateStr := in.UsageDate.UTC().Format("2006-01-02")
	status := in.Status
	if status == "" {
		status = "success"
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO agent_llm_usage
			(site_id, usage_date, provider_model, purpose, prompt_tokens, completion_tokens,
			 total_tokens, estimated_cost_usd, used_fallback, status, latency_ms, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.SiteID, dateStr, truncateStr(in.ProviderModel, 128), truncateStr(in.Purpose, 64),
		in.PromptTokens, in.CompletionTokens, in.TotalTokens, in.EstimatedCostUSD,
		in.UsedFallback, status, in.LatencyMS, truncateStr(in.ErrorMessage, 512),
	); err != nil {
		return fmt.Errorf("record llm usage: %w", err)
	}
	return nil
}

func (s *MySQLStore) GetDailyLLMUsageSummary(ctx context.Context, usageDate time.Time) (LLMUsageSummary, error) {
	dateStr := usageDate.UTC().Format("2006-01-02")
	var out LLMUsageSummary
	out.UsageDate = dateStr
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COALESCE(SUM(total_tokens), 0),
		       COALESCE(SUM(estimated_cost_usd), 0),
		       COALESCE(SUM(CASE WHEN status IN ('error', 'rate_limited', 'budget_blocked') THEN 1 ELSE 0 END), 0)
		FROM agent_llm_usage
		WHERE usage_date = ?`, dateStr,
	).Scan(&out.RequestsTotal, &out.TotalTokens, &out.EstimatedCostUSD, &out.ErrorsCount)
	if err != nil {
		return LLMUsageSummary{}, fmt.Errorf("get daily llm usage summary: %w", err)
	}
	return out, nil
}

func (s *MySQLStore) UpsertWorkerHeartbeat(ctx context.Context, rec WorkerHeartbeatRecord) error {
	status := rec.Status
	if status == "" {
		status = "running"
	}
	var stopped sql.NullTime
	if rec.StoppedAt != nil {
		stopped = sql.NullTime{Time: rec.StoppedAt.UTC(), Valid: true}
	}
	const q = `
		INSERT INTO agent_worker_heartbeats
			(worker_id, status, current_activity, heap_alloc_mb, sys_mem_mb, goroutines,
			 cpu_load_1m, memory_pressure, last_error, started_at, last_heartbeat_at, stopped_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, UTC_TIMESTAMP(6), ?)
		ON DUPLICATE KEY UPDATE
			status = VALUES(status),
			current_activity = VALUES(current_activity),
			heap_alloc_mb = VALUES(heap_alloc_mb),
			sys_mem_mb = VALUES(sys_mem_mb),
			goroutines = VALUES(goroutines),
			cpu_load_1m = VALUES(cpu_load_1m),
			memory_pressure = VALUES(memory_pressure),
			last_error = VALUES(last_error),
			last_heartbeat_at = UTC_TIMESTAMP(6),
			stopped_at = VALUES(stopped_at)`
	if _, err := s.db.ExecContext(ctx, q,
		truncateStr(rec.WorkerID, 128), status, truncateStr(rec.CurrentActivity, 255),
		rec.HeapAllocMB, rec.SysMemMB, rec.Goroutines, rec.CPULoad1M, rec.MemoryPressure,
		truncateStr(rec.LastError, 512), rec.StartedAt.UTC(), stopped,
	); err != nil {
		return fmt.Errorf("upsert worker heartbeat: %w", err)
	}
	return nil
}

func (s *MySQLStore) GetLatestWorkerHeartbeat(ctx context.Context) (WorkerHeartbeatRecord, error) {
	const q = `
		SELECT worker_id, status, current_activity, heap_alloc_mb, sys_mem_mb, goroutines,
		       cpu_load_1m, memory_pressure, last_error, started_at, last_heartbeat_at, stopped_at
		FROM agent_worker_heartbeats
		ORDER BY last_heartbeat_at DESC
		LIMIT 1`
	var r WorkerHeartbeatRecord
	var stopped sql.NullTime
	err := s.db.QueryRowContext(ctx, q).Scan(
		&r.WorkerID, &r.Status, &r.CurrentActivity, &r.HeapAllocMB, &r.SysMemMB, &r.Goroutines,
		&r.CPULoad1M, &r.MemoryPressure, &r.LastError, &r.StartedAt, &r.LastHeartbeatAt, &stopped,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkerHeartbeatRecord{}, ErrNotFound
	}
	if err != nil {
		return WorkerHeartbeatRecord{}, fmt.Errorf("get latest worker heartbeat: %w", err)
	}
	if stopped.Valid {
		t := stopped.Time
		r.StoppedAt = &t
	}
	return r, nil
}
