package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/monitor"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// JobHandler executes one scheduled job and returns status ("succeeded" or "noop"), summaryJSON, and notes.
type JobHandler func(ctx context.Context, site db.SiteRecord, acfg db.AgentConfigRecord, job db.AgentScheduledJobRecord) (status string, summaryJSON string, notes string, err error)

// Scheduler manages Asia/Kolkata persistent schedules and duplicate-safe lease execution.
type Scheduler struct {
	store    db.Store
	workerID string
	log      *slog.Logger
	tz       *time.Location
}

// New constructs a Scheduler pinned to timezoneName (default Asia/Kolkata).
func New(store db.Store, workerID, timezoneName string, log *slog.Logger) *Scheduler {
	if strings.TrimSpace(timezoneName) == "" {
		timezoneName = "Asia/Kolkata"
	}
	loc, err := time.LoadLocation(timezoneName)
	if err != nil {
		loc = time.FixedZone("IST", 5*3600+1800)
	}
	return &Scheduler{store: store, workerID: workerID, log: log, tz: loc}
}

// EnsureSiteDefaults initializes agent_configs and seeds all 12 persistent schedules in Asia/Kolkata.
func (s *Scheduler) EnsureSiteDefaults(ctx context.Context, site db.SiteRecord, cfgOwner, cfgRepo, cfgBranch string) (db.AgentConfigRecord, error) {
	acfg, err := s.store.GetOrCreateAgentConfig(ctx, site.ID, db.AgentConfigInput{
		Enabled:               true,
		AutoExecuteLowRisk:    false,
		AllowMediumRiskAuto:   false,
		RequirePRForChanges:   true,
		AuthorizedRepoOwner:   cfgOwner,
		AuthorizedRepoName:    cfgRepo,
		BaseBranch:            cfgBranch,
		Timezone:              "Asia/Kolkata",
		MaxConcurrentTasks:    2,
		MaxDailyGitHubChanges: 5,
		MemorySoftLimitMB:     750,
		CPULoadThreshold:      3.2,
	})
	if err != nil {
		return db.AgentConfigRecord{}, err
	}

	now := time.Now().UTC()
	jobs := DefaultJobSpecs(now, s.tz)
	if err := s.store.SeedAgentScheduledJobs(ctx, site.ID, jobs); err != nil {
		return acfg, err
	}
	return acfg, nil
}

// DefaultJobSpecs defines the 12 autonomous scheduled SEO jobs in Asia/Kolkata.
func DefaultJobSpecs(nowUTC time.Time, loc *time.Location) []db.AgentScheduledJobInput {
	if loc == nil {
		loc = time.FixedZone("IST", 5*3600+1800)
	}
	specs := []struct {
		key     string
		name    string
		desc    string
		cadence string
		spec    string
		prio    uint8
		timeout uint32
	}{
		{"uptime_health_5m", "Website Uptime & Critical Errors", "Every 5 minutes live availability and HTTP 5xx check via SSRF-safe fetcher.", "interval_5m", "5m", 1, 60},
		{"lightweight_technical_1h", "Lightweight Technical Health Check", "Hourly check for robots.txt, homepage canonical, title, viewport, and pending deploy verification.", "hourly", "1h", 2, 120},
		{"gsc_sync_daily", "Search Console Daily Synchronization", "Daily incremental Search Analytics & sitemaps synchronization when GSC is connected.", "daily", "06:00 IST", 3, 240},
		{"technical_seo_audit_daily", "Daily Technical SEO Audit", "Daily deterministic audit evaluation and finding lifecycle comparison.", "daily", "06:15 IST", 4, 240},
		{"keyword_analysis_daily", "Daily Keyword Opportunity Analysis", "Daily Search Console + crawled content keyword intelligence scoring.", "daily", "06:30 IST", 5, 240},
		{"pagespeed_monitor_daily", "Daily PageSpeed Monitoring", "Quota-guarded PSI v5 check respecting daily cap and 6h cache.", "daily", "06:45 IST", 6, 240},
		{"opportunity_prioritization_daily", "Daily Opportunity Prioritization & Planning", "Generates evidence-backed SEO tasks and deduplicated daily plans.", "daily", "07:00 IST", 7, 240},
		{"safe_improvement_daily", "Safe Improvement Execution Cycle", "Evaluates queued tasks against policy and executes permitted PR/verification steps when justified.", "daily", "07:30 IST", 8, 300},
		{"full_crawl_weekly", "Weekly Controlled Website Crawl", "Polite bounded full website crawl within configured URL/depth/rate limits.", "weekly", "Sun 02:00 IST", 9, 900},
		{"competitor_gap_weekly", "Weekly Competitor & Content Gap Review", "SSRF-safe public competitor comparison and service pillar coverage check.", "weekly", "Sun 03:30 IST", 10, 300},
		{"content_strategy_weekly", "Weekly Content Strategy Plan", "Reviews Macwell service-pillar coverage, internal links, and historical task outcomes.", "weekly", "Mon 08:00 IST", 11, 300},
		{"seo_report_monthly", "Monthly SEO Performance Report", "Evaluates before/after impacts and persists monthly SEO performance report.", "monthly", "Day 1 09:00 IST", 12, 300},
	}

	out := make([]db.AgentScheduledJobInput, 0, len(specs))
	for _, sp := range specs {
		out = append(out, db.AgentScheduledJobInput{
			JobKey:         sp.key,
			DisplayName:    sp.name,
			Description:    sp.desc,
			Cadence:        sp.cadence,
			ScheduleSpec:   sp.spec,
			Timezone:       "Asia/Kolkata",
			IsEnabled:      true,
			Priority:       sp.prio,
			TimeoutSeconds: sp.timeout,
			MaxRetries:     2,
			NextRunAt:      ComputeNextRun(sp.cadence, sp.spec, loc, nowUTC),
		})
	}
	return out
}

// ComputeNextRun computes the next UTC run time honoring Asia/Kolkata calendar boundaries.
func ComputeNextRun(cadence, spec string, loc *time.Location, fromUTC time.Time) time.Time {
	if loc == nil {
		loc = time.FixedZone("IST", 5*3600+1800)
	}
	localNow := fromUTC.In(loc)

	switch cadence {
	case "interval_5m":
		return fromUTC.Add(5 * time.Minute).UTC()
	case "hourly":
		return fromUTC.Add(1 * time.Hour).UTC()
	case "daily":
		h, m := parseClock(spec, 6, 0)
		target := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), h, m, 0, 0, loc)
		if !target.After(localNow) {
			target = target.AddDate(0, 0, 1)
		}
		return target.UTC()
	case "weekly":
		wd := time.Sunday
		if strings.Contains(strings.ToLower(spec), "mon") {
			wd = time.Monday
		}
		h, m := parseClock(spec, 2, 0)
		daysUntil := (int(wd) - int(localNow.Weekday()) + 7) % 7
		target := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), h, m, 0, 0, loc).AddDate(0, 0, daysUntil)
		if !target.After(localNow) {
			target = target.AddDate(0, 0, 7)
		}
		return target.UTC()
	case "monthly":
		h, m := parseClock(spec, 9, 0)
		target := time.Date(localNow.Year(), localNow.Month(), 1, h, m, 0, 0, loc)
		if !target.After(localNow) {
			target = time.Date(localNow.Year(), localNow.Month()+1, 1, h, m, 0, 0, loc)
		}
		return target.UTC()
	default:
		return fromUTC.Add(1 * time.Hour).UTC()
	}
}

func parseClock(spec string, defH, defM int) (int, int) {
	for _, part := range strings.Fields(spec) {
		if strings.Contains(part, ":") {
			hs, ms, ok := strings.Cut(part, ":")
			if ok {
				if h, err1 := strconv.Atoi(hs); err1 == nil && h >= 0 && h <= 23 {
					if m, err2 := strconv.Atoi(ms); err2 == nil && m >= 0 && m <= 59 {
						return h, m
					}
				}
			}
		}
	}
	return defH, defM
}

// RunDueJobs claims up to maxJobs due scheduled jobs atomically and executes them safely.
func (s *Scheduler) RunDueJobs(ctx context.Context, maxJobs int, handler JobHandler) (int, error) {
	due, err := s.store.ClaimDueAgentJobs(ctx, s.workerID, time.Now().UTC(), 10*time.Minute, maxJobs)
	if err != nil {
		return 0, err
	}
	ran := 0
	for _, job := range due {
		if ctx.Err() != nil {
			break
		}
		s.executeLockedJob(ctx, job, "scheduled", handler)
		ran++
	}
	return ran, nil
}

// RunManualJob acquires an exclusive DB lease for a specific job key and runs it immediately.
func (s *Scheduler) RunManualJob(ctx context.Context, siteID uint64, jobKey string, handler JobHandler) (db.AgentJobExecutionRecord, bool, error) {
	job, locked, err := s.store.TryLockAgentJobByKey(ctx, siteID, jobKey, s.workerID, 10*time.Minute)
	if err != nil {
		return db.AgentJobExecutionRecord{}, false, err
	}
	if !locked {
		return db.AgentJobExecutionRecord{}, false, nil
	}
	execRec := s.executeLockedJob(ctx, job, "manual", handler)
	return execRec, true, nil
}

func (s *Scheduler) executeLockedJob(ctx context.Context, job db.AgentScheduledJobRecord, triggerType string, handler JobHandler) db.AgentJobExecutionRecord {
	persistCtx := context.WithoutCancel(ctx)
	execRec, err := s.store.CreateAgentJobExecution(persistCtx, db.AgentJobExecutionInput{
		JobID:       job.ID,
		SiteID:      job.SiteID,
		JobKey:      job.JobKey,
		TriggerType: triggerType,
		Status:      "running",
		WorkerID:    s.workerID,
		Attempt:     1,
	})
	if err != nil {
		if s.log != nil {
			s.log.Warn("failed to insert job execution record", "job_key", job.JobKey, "error", err)
		}
		return db.AgentJobExecutionRecord{}
	}

	start := time.Now()
	nextRun := ComputeNextRun(job.Cadence, job.ScheduleSpec, s.tz, time.Now().UTC())

	site, err := s.store.GetSiteByID(ctx, job.SiteID)
	if err != nil {
		_ = s.store.FinishAgentJobExecution(persistCtx, execRec.ID, job.ID, "failed", nextRun, "", "Site lookup failed", err.Error(), elapsedMS(start))
		return execRec
	}
	acfg, err := s.store.GetOrCreateAgentConfig(ctx, job.SiteID, db.AgentConfigInput{Enabled: true})
	if err != nil {
		_ = s.store.FinishAgentJobExecution(persistCtx, execRec.ID, job.ID, "failed", nextRun, "", "Agent config lookup failed", err.Error(), elapsedMS(start))
		return execRec
	}

	// Respect VPS memory & CPU pressure for noncritical heavy workloads.
	sys := monitor.SampleSystemMetrics(acfg.MemorySoftLimitMB, acfg.CPULoadThreshold)
	if sys.AnyPressure && job.JobKey != "uptime_health_5m" && triggerType != "manual" {
		notes := fmt.Sprintf("Skipped due to host resource pressure (sys_mem=%.1fMB limit=%dMB, cpu_load=%.2f threshold=%.2f)", sys.SysMemMB, acfg.MemorySoftLimitMB, sys.CPULoad1M, acfg.CPULoadThreshold)
		_ = s.store.FinishAgentJobExecution(persistCtx, execRec.ID, job.ID, "skipped_pressure", nextRun, "", notes, "", elapsedMS(start))
		return execRec
	}

	timeout := time.Duration(job.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	jobCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	status, sumJSON, notes, runErr := handler(jobCtx, site, acfg, job)
	dur := elapsedMS(start)
	if runErr != nil {
		_ = s.store.FinishAgentJobExecution(persistCtx, execRec.ID, job.ID, "failed", nextRun, sumJSON, notes, runErr.Error(), dur)
		execRec.Status = "failed"
		execRec.ErrorMessage = runErr.Error()
		return execRec
	}
	if status == "" {
		status = "succeeded"
	}
	_ = s.store.FinishAgentJobExecution(persistCtx, execRec.ID, job.ID, status, nextRun, sumJSON, notes, "", dur)
	execRec.Status = status
	execRec.SummaryJSON = sumJSON
	execRec.Notes = notes
	return execRec
}

func elapsedMS(start time.Time) uint32 {
	ms := time.Since(start).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	if ms > 4_000_000_000 {
		ms = 4_000_000_000
	}
	return uint32(ms) // #nosec G115 -- clamped 0..4B ms
}
