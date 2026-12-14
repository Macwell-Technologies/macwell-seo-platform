package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/executor"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/monitor"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/planner"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/queue"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/scheduler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crawler"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/github"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/google"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/intelligence"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/keywords"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/pagespeed"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/seo"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/website"
)

// Dependencies bundles existing platform services used by the persistent autonomous agent.
type Dependencies struct {
	Config    config.Config
	Store     db.Store
	Log       *slog.Logger
	Google    *google.Service
	Crawler   *crawler.Service
	Auditor   *seo.Auditor
	Keywords  *keywords.Engine
	PageSpeed *pagespeed.Service
	Intel     *intelligence.Engine
}

// Supervisor coordinates the persistent background worker lifecycle independently of HTTP traffic.
type Supervisor struct {
	cfg       config.Config
	store     db.Store
	log       *slog.Logger
	workerID  string
	startedAt time.Time

	google    *google.Service
	crawler   *crawler.Service
	auditor   *seo.Auditor
	keywords  *keywords.Engine
	pagespeed *pagespeed.Service
	intel     *intelligence.Engine

	LLM       *llm.Client
	GitHub    *github.Client
	Website   *website.Adapter
	Monitor   *monitor.Monitor
	Planner   *planner.Planner
	Executor  *executor.Executor
	Queue     *queue.Queue
	Scheduler *scheduler.Scheduler

	mu       sync.Mutex
	running  bool
	cancelFn context.CancelFunc
	doneCh   chan struct{}
}

// NewSupervisor initializes all Phase 5 agent subsystems safely.
func NewSupervisor(deps Dependencies) *Supervisor {
	host, _ := os.Hostname()
	if host == "" {
		host = "worker"
	}
	workerID := fmt.Sprintf("agent-%s-%d", host, os.Getpid())

	llmClient := llm.NewClient(deps.Config, deps.Store, deps.Log)
	ghClient := github.NewClient(deps.Config, deps.Log)
	webAdapter := website.NewAdapter(deps.Config, ghClient)
	mon := monitor.New(deps.Store)
	pl := planner.New(deps.Store, llmClient)
	ex := executor.New(deps.Config, deps.Store, ghClient, mon, deps.Log)
	ex.SetWebsiteAdapter(webAdapter)
	ex.SetLLMClient(llmClient)
	q := queue.New(deps.Store, ex, workerID, deps.Log)
	sc := scheduler.New(deps.Store, workerID, deps.Config.AgentTimezone, deps.Log)

	return &Supervisor{
		cfg:       deps.Config,
		store:     deps.Store,
		log:       deps.Log,
		workerID:  workerID,
		google:    deps.Google,
		crawler:   deps.Crawler,
		auditor:   deps.Auditor,
		keywords:  deps.Keywords,
		pagespeed: deps.PageSpeed,
		intel:     deps.Intel,
		LLM:       llmClient,
		GitHub:    ghClient,
		Website:   webAdapter,
		Monitor:   mon,
		Planner:   pl,
		Executor:  ex,
		Queue:     q,
		Scheduler: sc,
	}
}

// Start launches the persistent background worker loop independent of HTTP requests.
func (s *Supervisor) Start(parentCtx context.Context) {
	s.mu.Lock()
	if s.running || !s.cfg.AgentEnabled {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parentCtx)
	s.cancelFn = cancel
	s.doneCh = make(chan struct{})
	s.running = true
	s.startedAt = time.Now().UTC()
	s.mu.Unlock()

	go s.loop(ctx)
}

// Shutdown stops the background worker gracefully and records final stopped heartbeat.
func (s *Supervisor) Shutdown(timeoutCtx context.Context) {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	cancel := s.cancelFn
	done := s.doneCh
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	select {
	case <-done:
	case <-timeoutCtx.Done():
	}
}

// WorkerID returns this supervisor's persistent lease identity.
func (s *Supervisor) WorkerID() string { return s.workerID }

func (s *Supervisor) loop(ctx context.Context) {
	defer func() {
		now := time.Now().UTC()
		_ = s.store.UpsertWorkerHeartbeat(context.Background(), db.WorkerHeartbeatRecord{
			WorkerID:        s.workerID,
			Status:          "stopped",
			CurrentActivity: "shutdown",
			StartedAt:       s.startedAt,
			StoppedAt:       &now,
		})
		s.mu.Lock()
		s.running = false
		if s.doneCh != nil {
			close(s.doneCh)
		}
		s.mu.Unlock()
	}()

	// Recover expired locks left over from crashes or container restarts immediately.
	if recCnt, err := s.Queue.RecoverExpiredLocks(ctx); err == nil && recCnt > 0 && s.log != nil {
		s.log.Info("recovered stale autonomous agent locks", "recovered_count", recCnt)
	}
	s.EnsurePrimarySiteDefaults(ctx)

	interval := s.cfg.AgentPollInterval
	if interval <= 0 {
		interval = 15 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	s.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

// EnsurePrimarySiteDefaults initializes agent config and 12 IST schedules for configured sites.
func (s *Supervisor) EnsurePrimarySiteDefaults(ctx context.Context) {
	sites, err := s.store.ListSites(ctx)
	if err != nil {
		return
	}
	for _, site := range sites {
		_, _ = s.Scheduler.EnsureSiteDefaults(ctx, site, s.cfg.GitHubOwner, s.cfg.GitHubRepo, s.cfg.GitHubBaseBranch)
	}
}

func (s *Supervisor) tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	s.EnsurePrimarySiteDefaults(ctx)

	sys := monitor.SampleSystemMetrics(uint32(maxInt(256, s.cfg.AgentMemoryLimitMB)), s.cfg.AgentCPULoadLimit) // #nosec G115 -- guarded >= 256
	hbStatus := "running"
	activity := "monitoring schedule & task queue"
	if sys.AnyPressure {
		hbStatus = "paused_pressure"
		activity = "resource pressure backoff active"
	}
	_ = s.store.UpsertWorkerHeartbeat(ctx, db.WorkerHeartbeatRecord{
		WorkerID:        s.workerID,
		Status:          hbStatus,
		CurrentActivity: activity,
		HeapAllocMB:     sys.HeapAllocMB,
		SysMemMB:        sys.SysMemMB,
		Goroutines:      sys.Goroutines,
		CPULoad1M:       sys.CPULoad1M,
		MemoryPressure:  sys.AnyPressure,
		StartedAt:       s.startedAt,
	})

	_, _ = s.Scheduler.RunDueJobs(ctx, 2, s.HandleScheduledJob)

	if sys.AnyPressure {
		return
	}
	sites, err := s.store.ListSites(ctx)
	if err != nil || len(sites) == 0 {
		return
	}
	for _, site := range sites {
		if ctx.Err() != nil {
			return
		}
		acfg, err := s.store.GetOrCreateAgentConfig(ctx, site.ID, db.AgentConfigInput{Enabled: true})
		if err != nil || !acfg.Enabled {
			continue
		}
		_, _ = s.Queue.ProcessPending(ctx, site, acfg, int(acfg.MaxConcurrentTasks))
		_, _ = s.Executor.VerifyPendingChanges(ctx, site)
	}
}

// HandleScheduledJob dispatches persistent job keys safely across Phases 3, 4, and 5 modules.
func (s *Supervisor) HandleScheduledJob(ctx context.Context, site db.SiteRecord, acfg db.AgentConfigRecord, job db.AgentScheduledJobRecord) (string, string, string, error) {
	switch job.JobKey {
	case "uptime_health_5m", "lightweight_technical_1h":
		snap := s.Monitor.ProbeURL(ctx, site, site.BaseURL)
		raw, _ := json.Marshal(snap)
		if !snap.Healthy {
			return "failed", string(raw), fmt.Sprintf("Health check unhealthy: HTTP=%d %s", snap.StatusCode, snap.CheckError), fmt.Errorf("live health probe unhealthy: %s", snap.CheckError)
		}
		if job.JobKey == "lightweight_technical_1h" {
			verified, _ := s.Executor.VerifyPendingChanges(ctx, site)
			return "succeeded", string(raw), fmt.Sprintf("HTTP=%d TTFB=%dms | verified pending changes=%d", snap.StatusCode, snap.TTFBMS, verified), nil
		}
		return "succeeded", string(raw), fmt.Sprintf("Website reachable HTTP=%d TTFB=%dms", snap.StatusCode, snap.TTFBMS), nil

	case "gsc_sync_daily":
		if s.google == nil {
			return "noop", `{"skipped":"google_oauth_unconfigured"}`, "No action: Google OAuth not configured", nil
		}
		res, err := s.google.SyncGSCIncremental(ctx, site.ID)
		if err != nil {
			// Missing connection is a truthful noop/setup_required, not a crash loop.
			return "noop", fmt.Sprintf(`{"reason":%q}`, err.Error()), "Search Console not connected for site: " + err.Error(), nil
		}
		raw, _ := json.Marshal(res)
		return "succeeded", string(raw), fmt.Sprintf("Synced %d GSC rows and %d sitemaps (%s..%s)", res.RowsSynced, res.SitemapsSync, res.StartDate, res.EndDate), nil

	case "technical_seo_audit_daily":
		if s.auditor == nil {
			return "noop", "", "Auditor unavailable", nil
		}
		audit, err := s.auditor.AuditLatestCrawl(ctx, site.ID)
		if err != nil {
			return "noop", "", "No completed crawl available to audit yet", nil
		}
		raw, _ := json.Marshal(audit)
		return "succeeded", string(raw), fmt.Sprintf("Evaluated crawl #%d: health=%d findings=%d", audit.CrawlRunID, audit.HealthScore, audit.FindingsTotal), nil

	case "keyword_analysis_daily":
		if s.keywords == nil {
			return "noop", "", "Keyword engine unavailable", nil
		}
		sum, err := s.keywords.AnalyzeSite(ctx, site.ID)
		if err != nil {
			return "failed", "", "Keyword analysis error", err
		}
		raw, _ := json.Marshal(sum)
		return "succeeded", string(raw), fmt.Sprintf("Analyzed %d GSC queries -> %d keyword opportunities", sum.QueriesAnalyzed, sum.OpportunitiesSaved), nil

	case "pagespeed_monitor_daily":
		if s.pagespeed == nil || !s.pagespeed.IsConfigured() {
			return "noop", `{"psi_configured":false}`, "No action: GOOGLE_PSI_API_KEY not configured", nil
		}
		res, err := s.pagespeed.RunAudit(ctx, site, site.BaseURL, "mobile", false)
		if err != nil {
			return "noop", fmt.Sprintf(`{"reason":%q}`, err.Error()), "PageSpeed check skipped: " + err.Error(), nil
		}
		raw, _ := json.Marshal(res)
		return "succeeded", string(raw), fmt.Sprintf("PageSpeed mobile check completed (%s, cached=%v)", res.Audit.DataSource, res.FromCache), nil

	case "opportunity_prioritization_daily", "content_strategy_weekly":
		if s.intel != nil {
			_, _ = s.intel.RefreshSiteOpportunities(ctx, site.ID)
		}
		planType := "daily"
		if job.JobKey == "content_strategy_weekly" {
			planType = "weekly"
		}
		sum, err := s.Planner.BuildAndEnqueuePlan(ctx, site, acfg, planType, nil)
		if err != nil {
			return "failed", "", "Planner failed", err
		}
		raw, _ := json.Marshal(sum)
		if sum.TasksCreated == 0 {
			return "noop", string(raw), "No new justified SEO tasks beyond existing queue/cooldown", nil
		}
		return "succeeded", string(raw), fmt.Sprintf("Created plan #%d with %d new task(s)", sum.PlanID, sum.TasksCreated), nil

	case "safe_improvement_daily":
		n, err := s.Queue.ProcessPending(ctx, site, acfg, int(acfg.MaxConcurrentTasks))
		if err != nil {
			return "failed", "", "Queue execution failed", err
		}
		v, _ := s.Executor.VerifyPendingChanges(ctx, site)
		if n == 0 && v == 0 {
			return "noop", `{"tasks_processed":0}`, "No justified safe improvements pending", nil
		}
		return "succeeded", fmt.Sprintf(`{"tasks_processed":%d,"changes_verified":%d}`, n, v), fmt.Sprintf("Processed %d queued task(s); verified %d pending change(s)", n, v), nil

	case "full_crawl_weekly":
		if s.crawler == nil {
			return "noop", "", "Crawler unavailable", nil
		}
		run, err := s.crawler.ExecuteCrawlSync(ctx, site, crawler.CrawlOptions{
			MaxPages:    minU32(site.MaxCrawlPages, 150),
			DelayMS:     maxU32(site.CrawlDelayMS, 500),
			Concurrency: 1,
			TriggerType: "scheduled",
		})
		if err != nil {
			return "failed", "", "Scheduled crawl failed", err
		}
		raw, _ := json.Marshal(run)
		return "succeeded", string(raw), fmt.Sprintf("Weekly crawl #%d completed: %d page(s)", run.ID, run.PagesCrawled), nil

	case "competitor_gap_weekly":
		evaluated, _ := s.Monitor.EvaluatePendingImpacts(ctx, site)
		discSummary := "auto-discovery skipped"
		if s.intel != nil {
			var llmArg *llm.Client
			if acfg.AutoDiscoverCompetitors {
				llmArg = s.LLM
			}
			if dRes, dErr := s.intel.DiscoverAndAnalyzeCompetitors(ctx, site, llmArg, 4); dErr == nil {
				discSummary = fmt.Sprintf("analyzed %d competitor(s), saved %d opportunity(s)", dRes.CompetitorsAnalyzed, dRes.OpportunitiesSaved)
				_, _ = s.Planner.BuildAndEnqueuePlan(ctx, site, acfg, "weekly", nil)
			}
		}
		return "succeeded", fmt.Sprintf(`{"impacts_evaluated":%d}`, evaluated), fmt.Sprintf("Evaluated %d impact window(s); competitor discovery (%s)", evaluated, discSummary), nil

	case "seo_report_monthly":
		impacts, _ := s.Monitor.EvaluatePendingImpacts(ctx, site)
		health, _ := s.intel.GetWebsiteHealth(ctx, site.ID)
		raw, _ := json.Marshal(map[string]any{
			"impacts_evaluated": impacts,
			"health_summary":    health,
			"generated_at":      time.Now().UTC().Format(time.RFC3339),
		})
		return "succeeded", string(raw), fmt.Sprintf("Monthly SEO review generated (impacts evaluated=%d)", impacts), nil

	default:
		return "noop", "", "Unknown job key skipped", nil
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minU32(a, b uint32) uint32 {
	if a > 0 && a < b {
		return a
	}
	return b
}

func maxU32(a, b uint32) uint32 {
	if a > b {
		return a
	}
	return b
}
