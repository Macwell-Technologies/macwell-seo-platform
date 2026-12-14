package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	mysqlmigrate "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/migrations"
)

func TestPhase5MySQLPersistenceIntegration(t *testing.T) {
	if os.Getenv("RUN_DB_TESTS") != "1" {
		t.Skip("set RUN_DB_TESTS=1 with TEST_DB_* env vars to run Phase 5 MySQL integration test")
	}

	port := 3306
	if p := os.Getenv("TEST_DB_PORT"); p != "" {
		parsed, err := strconv.Atoi(p)
		if err != nil {
			t.Fatalf("invalid TEST_DB_PORT: %v", err)
		}
		port = parsed
	}
	host := os.Getenv("TEST_DB_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	dbName := os.Getenv("TEST_DB_NAME")
	if dbName == "" {
		dbName = "test_macwell_seo"
	}

	cfg := config.Config{
		DBHost:            host,
		DBPort:            port,
		DBName:            dbName,
		DBUser:            os.Getenv("TEST_DB_USER"),
		DBPassword:        os.Getenv("TEST_DB_PASSWORD"),
		DBTLSMode:         "false",
		DBMaxOpenConns:    5,
		DBMaxIdleConns:    2,
		DBConnMaxLifetime: 5 * time.Minute,
	}

	migSQLDB, err := sql.Open("mysql", BuildMySQLConfig(cfg, true).FormatDSN())
	if err != nil {
		t.Fatalf("open migration db: %v", err)
	}
	driver, err := mysqlmigrate.WithInstance(migSQLDB, &mysqlmigrate.Config{MigrationsTable: "schema_migrations", DatabaseName: cfg.DBName})
	if err != nil {
		t.Fatalf("mysql migrate driver: %v", err)
	}
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		t.Fatalf("iofs source: %v", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, "mysql", driver)
	if err != nil {
		t.Fatalf("create migrator: %v", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("apply migrations: %v", err)
	}
	_, _ = m.Close()

	ctx := context.Background()
	sqlDB, err := OpenMySQL(ctx, cfg)
	if err != nil {
		t.Fatalf("OpenMySQL failed: %v", err)
	}
	defer sqlDB.Close()
	store := NewMySQLStore(sqlDB)

	email := "p5-int-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "@macwelltechnologies.com"
	hash, _ := auth.HashPassword("Phase5IntPass123!")
	user, err := store.CreateUser(ctx, email, "Phase5 Admin", hash, auth.RoleAdmin)
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	defer func() { _, _ = sqlDB.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, user.ID) }()

	domain := "p5-" + strconv.FormatInt(time.Now().UnixNano(), 10) + ".example.com"
	site, err := store.CreateSite(ctx, domain, "https://"+domain, "Phase5 Test Site", false, user.ID)
	if err != nil {
		t.Fatalf("CreateSite failed: %v", err)
	}
	defer func() { _, _ = sqlDB.ExecContext(ctx, `DELETE FROM sites WHERE id = ?`, site.ID) }()

	// 1. Agent config & scheduler duplicate claim lock
	acfg, err := store.GetOrCreateAgentConfig(ctx, site.ID, AgentConfigInput{Enabled: true, RequirePRForChanges: true})
	if err != nil || !acfg.Enabled || acfg.Timezone != "Asia/Kolkata" {
		t.Fatalf("GetOrCreateAgentConfig failed: %+v err=%v", acfg, err)
	}

	now := time.Now().UTC()
	if err := store.SeedAgentScheduledJobs(ctx, site.ID, []AgentScheduledJobInput{{
		JobKey: "uptime_health_5m", DisplayName: "Uptime Check", Description: "5m check",
		Cadence: "interval_5m", ScheduleSpec: "5m", Timezone: "Asia/Kolkata", IsEnabled: true,
		Priority: 1, TimeoutSeconds: 60, MaxRetries: 2, NextRunAt: now.Add(-time.Minute),
	}}); err != nil {
		t.Fatalf("SeedAgentScheduledJobs failed: %v", err)
	}

	claimed1, err := store.ClaimDueAgentJobs(ctx, "worker-1", now, 5*time.Minute, 5)
	if err != nil || len(claimed1) == 0 {
		t.Fatalf("expected worker-1 to claim due job, got len=%d err=%v", len(claimed1), err)
	}
	claimed2, err := store.ClaimDueAgentJobs(ctx, "worker-2", now, 5*time.Minute, 5)
	if err != nil {
		t.Fatalf("worker-2 claim error: %v", err)
	}
	for _, j := range claimed2 {
		if j.SiteID == site.ID && j.JobKey == "uptime_health_5m" {
			t.Fatal("duplicate lock claim allowed for already-locked scheduled job")
		}
	}

	execRec, err := store.CreateAgentJobExecution(ctx, AgentJobExecutionInput{
		JobID: claimed1[0].ID, SiteID: site.ID, JobKey: "uptime_health_5m", TriggerType: "scheduled", WorkerID: "worker-1",
	})
	if err != nil {
		t.Fatalf("CreateAgentJobExecution failed: %v", err)
	}
	if err := store.FinishAgentJobExecution(ctx, execRec.ID, claimed1[0].ID, "succeeded", now.Add(5*time.Minute), `{"ok":true}`, "Healthy", "", 120); err != nil {
		t.Fatalf("FinishAgentJobExecution failed: %v", err)
	}

	// 2. Plan, idempotent task queue, expired lease recovery
	plan, err := store.CreateAgentPlan(ctx, AgentPlanInput{
		SiteID: site.ID, PlanType: "daily", Title: "Daily Plan", Summary: "Prioritized metadata task",
		TasksGenerated: 1, GeneratedBy: "deterministic",
	})
	if err != nil {
		t.Fatalf("CreateAgentPlan failed: %v", err)
	}

	idemKey := crypto.HashTokenSHA256("task|meta_title|" + domain)
	t1, created, err := store.EnqueueAgentTask(ctx, AgentTaskInput{
		SiteID: site.ID, PlanID: &plan.ID, IdempotencyKey: idemKey, SourceType: "technical_finding",
		ActionCategory: "meta_title", Title: "Fix missing title", Description: "Add descriptive title",
		Evidence: "Empty <title> on home page", Confidence: 0.95, Severity: "high", PriorityScore: 80,
		EstimatedEffort: "low", RiskLevel: "low", RequiredPermission: "low_risk_auto",
		RollbackPlan: "Revert title commit", Status: "queued", MaxAttempts: 3,
	})
	if err != nil || !created {
		t.Fatalf("first EnqueueAgentTask failed: created=%v err=%v", created, err)
	}
	tDup, createdDup, err := store.EnqueueAgentTask(ctx, AgentTaskInput{
		SiteID: site.ID, IdempotencyKey: idemKey, ActionCategory: "meta_title", Title: "Dup",
		Description: "Dup", Evidence: "Dup",
	})
	if err != nil || createdDup || tDup.ID != t1.ID {
		t.Fatalf("expected idempotent duplicate return same task ID, created=%v id1=%d id2=%d err=%v", createdDup, t1.ID, tDup.ID, err)
	}

	// Simulate crash by claiming with expired lease and recovering
	claimNow := time.Now().UTC().Add(time.Second)
	claimedTasks, err := store.ClaimDueAgentTasks(ctx, "worker-dead", claimNow, -1*time.Minute, 5)
	if err != nil || len(claimedTasks) == 0 {
		t.Fatalf("ClaimDueAgentTasks failed: len=%d err=%v", len(claimedTasks), err)
	}
	recovered, err := store.RecoverExpiredAgentLocks(ctx, claimNow)
	if err != nil || recovered == 0 {
		t.Fatalf("RecoverExpiredAgentLocks expected >= 1 recovered lock, got %d err=%v", recovered, err)
	}

	// 3. Approval single-use nonce + replay prevention
	nonce := crypto.HashTokenSHA256("nonce|" + strconv.FormatInt(time.Now().UnixNano(), 10))
	exp := now.Add(24 * time.Hour)
	app, err := store.CreateAgentApproval(ctx, AgentApprovalInput{
		SiteID: site.ID, TaskID: t1.ID, ApprovalNonce: nonce, Title: "Approve change",
		RiskLevel: "high", ActionCategory: "service_page_rewrite", Evidence: "Verified evidence",
		ProposedDiff: "--- a\n+++ b", ExpectedImpact: "Clearer service copy", RollbackPlan: "git revert", ExpiresAt: &exp,
	})
	if err != nil {
		t.Fatalf("CreateAgentApproval failed: %v", err)
	}
	decided, err := store.DecideAgentApproval(ctx, app.ID, true, user.ID, "Approved for PR")
	if err != nil || decided.Status != "approved" {
		t.Fatalf("DecideAgentApproval failed: %+v err=%v", decided, err)
	}
	claimedApproved, err := store.ClaimDueAgentTasks(ctx, "worker-approved", time.Now().UTC().Add(time.Second), 5*time.Minute, 2)
	if err != nil || len(claimedApproved) != 1 || claimedApproved[0].PreClaimStatus != "approved" || claimedApproved[0].Status != "running" {
		t.Fatalf("expected approved task claim to preserve PreClaimStatus=approved, got %+v err=%v", claimedApproved, err)
	}
	if _, err := store.DecideAgentApproval(ctx, app.ID, false, user.ID, "Double decide"); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate approval decision, got %v", err)
	}
	ok1, err := store.ConsumeApprovedNonce(ctx, app.ID, nonce)
	if err != nil || !ok1 {
		t.Fatalf("first ConsumeApprovedNonce failed: ok=%v err=%v", ok1, err)
	}
	ok2, err := store.ConsumeApprovedNonce(ctx, app.ID, nonce)
	if err != nil || ok2 {
		t.Fatalf("expected approval replay ConsumeApprovedNonce to return false, got ok=%v err=%v", ok2, err)
	}

	// 4. Decision log, GitHub change, impact, LLM usage, heartbeat
	if err := store.InsertAgentDecision(ctx, AgentDecisionInput{
		SiteID: site.ID, TaskID: &t1.ID, DecisionType: "policy_gate", Outcome: "approved",
		Rationale: "Approved by admin", PolicyRule: "high_risk_requires_human", RiskLevel: "high", ActorType: "admin", ActorUserID: &user.ID,
	}); err != nil {
		t.Fatalf("InsertAgentDecision failed: %v", err)
	}
	ghCh, err := store.CreateGitHubChange(ctx, GitHubChangeInput{
		SiteID: site.ID, TaskID: &t1.ID, ApprovalID: &app.ID, RepoOwner: "Macwell-Technologies",
		RepoName: "macwell-seo-platform", BaseBranch: "main", BranchName: "seo-agent/test",
		CIStatus: "pending", DeploymentStatus: "pending", VerificationNotes: "Opened draft PR",
	})
	if err != nil {
		t.Fatalf("CreateGitHubChange failed: %v", err)
	}
	if _, err := store.CreateChangeImpact(ctx, ChangeImpactInput{
		SiteID: site.ID, ChangeID: ghCh.ID, TaskID: &t1.ID, TargetURL: "https://" + domain + "/", EvaluationWindowDays: 7,
	}); err != nil {
		t.Fatalf("CreateChangeImpact failed: %v", err)
	}
	if err := store.RecordLLMUsage(ctx, LLMUsageInput{
		SiteID: &site.ID, UsageDate: now, ProviderModel: "gpt-4o-mini", Purpose: "explain",
		PromptTokens: 100, CompletionTokens: 50, TotalTokens: 150, EstimatedCostUSD: 0.001, Status: "success", LatencyMS: 200,
	}); err != nil {
		t.Fatalf("RecordLLMUsage failed: %v", err)
	}
	if err := store.UpsertWorkerHeartbeat(ctx, WorkerHeartbeatRecord{
		WorkerID: "test-hb-" + strconv.FormatInt(now.UnixNano(), 10), Status: "running",
		CurrentActivity: "idle", HeapAllocMB: 22.5, SysMemMB: 64.0, Goroutines: 12, StartedAt: now,
	}); err != nil {
		t.Fatalf("UpsertWorkerHeartbeat failed: %v", err)
	}

	// 5. Social & Business Profile Publishing Hub persistence
	channels, err := store.ListSocialChannels(ctx, site.ID)
	if err != nil || len(channels) < 7 {
		t.Fatalf("expected >=7 seeded social channels, got %d err=%v", len(channels), err)
	}
	post, err := store.CreateSocialPost(ctx, SocialPostInput{
		SiteID: site.ID, Title: "Amreli Software Launch", BaseContent: "Custom ERP & SaaS engineering in Amreli, Gujarat.",
		TargetPlatformsJSON: `["google_business_profile","linkedin"]`, Status: "draft",
	})
	if err != nil || post.ID == 0 {
		t.Fatalf("CreateSocialPost failed: %+v err=%v", post, err)
	}
}
