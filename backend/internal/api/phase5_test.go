package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

var memPhase5Mu sync.Mutex

func (m *memoryStore) ensurePhase5Maps() {
	m.ensurePhase4Maps()
	if m.agentConfigs == nil {
		m.agentConfigs = map[uint64]db.AgentConfigRecord{}
		m.agentJobs = map[uint64]db.AgentScheduledJobRecord{}
		m.agentExecs = []db.AgentJobExecutionRecord{}
		m.agentPlans = []db.AgentPlanRecord{}
		m.agentTasks = map[uint64]db.AgentTaskRecord{}
		m.agentAttempts = map[uint64][]db.AgentTaskAttemptRecord{}
		m.agentApprovals = map[uint64]db.AgentApprovalRecord{}
		m.agentDecisions = []db.AgentDecisionRecord{}
		m.agentChanges = []db.GitHubChangeRecord{}
		m.agentImpacts = []db.ChangeImpactRecord{}
		m.agentLLMUsage = []db.LLMUsageInput{}
	}
}

func (m *memoryStore) GetOrCreateAgentConfig(ctx context.Context, siteID uint64, def db.AgentConfigInput) (db.AgentConfigRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	if r, ok := m.agentConfigs[siteID]; ok {
		return r, nil
	}
	rec := db.AgentConfigRecord{
		ID:                    siteID,
		SiteID:                siteID,
		Enabled:               true,
		RequirePRForChanges:   true,
		AuthorizedRepoOwner:   "Macwell-Technologies",
		AuthorizedRepoName:    "macwell-seo-platform",
		BaseBranch:            "main",
		Timezone:              "Asia/Kolkata",
		MaxConcurrentTasks:    2,
		MaxDailyGitHubChanges: 5,
		MemorySoftLimitMB:     750,
		CPULoadThreshold:      3.2,
		AllowedAutoCategories: `["meta_title","meta_description","internal_link"]`,
		CreatedAt:             time.Now().UTC(),
		UpdatedAt:             time.Now().UTC(),
	}
	m.agentConfigs[siteID] = rec
	return rec, nil
}

func (m *memoryStore) UpdateAgentConfig(ctx context.Context, siteID uint64, patch db.AgentConfigUpdate, updatedBy uint64) (db.AgentConfigRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	rec := m.agentConfigs[siteID]
	rec.SiteID = siteID
	if patch.Enabled != nil {
		rec.Enabled = *patch.Enabled
	}
	if patch.AutoExecuteLowRisk != nil {
		rec.AutoExecuteLowRisk = *patch.AutoExecuteLowRisk
	}
	if patch.AllowMediumRiskAuto != nil {
		rec.AllowMediumRiskAuto = *patch.AllowMediumRiskAuto
	}
	if patch.RequirePRForChanges != nil {
		rec.RequirePRForChanges = *patch.RequirePRForChanges
	}
	if patch.AutoMergeLowRiskPR != nil {
		rec.AutoMergeLowRiskPR = *patch.AutoMergeLowRiskPR
	}
	if patch.RequirePeerReview != nil {
		rec.RequirePeerReview = *patch.RequirePeerReview
	}
	if patch.AutoDiscoverCompetitors != nil {
		rec.AutoDiscoverCompetitors = *patch.AutoDiscoverCompetitors
	}
	rec.UpdatedBy = &updatedBy
	rec.UpdatedAt = time.Now().UTC()
	m.agentConfigs[siteID] = rec
	return rec, nil
}

func (m *memoryStore) SeedAgentScheduledJobs(ctx context.Context, siteID uint64, jobs []db.AgentScheduledJobInput) error {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	for _, j := range jobs {
		exists := false
		for _, ex := range m.agentJobs {
			if ex.SiteID == siteID && ex.JobKey == j.JobKey {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		m.seqCounter++
		m.agentJobs[m.seqCounter] = db.AgentScheduledJobRecord{
			ID: m.seqCounter, SiteID: siteID, JobKey: j.JobKey, DisplayName: j.DisplayName,
			Description: j.Description, Cadence: j.Cadence, ScheduleSpec: j.ScheduleSpec, Timezone: j.Timezone,
			IsEnabled: j.IsEnabled, Priority: j.Priority, TimeoutSeconds: j.TimeoutSeconds, MaxRetries: j.MaxRetries,
			NextRunAt: j.NextRunAt, LastStatus: "never", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		}
	}
	return nil
}

func (m *memoryStore) ListAgentScheduledJobs(ctx context.Context, siteID uint64) ([]db.AgentScheduledJobRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	out := []db.AgentScheduledJobRecord{}
	for _, j := range m.agentJobs {
		if j.SiteID == siteID {
			out = append(out, j)
		}
	}
	return out, nil
}

func (m *memoryStore) GetAgentScheduledJob(ctx context.Context, id uint64) (db.AgentScheduledJobRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	j, ok := m.agentJobs[id]
	if !ok {
		return db.AgentScheduledJobRecord{}, db.ErrNotFound
	}
	return j, nil
}

func (m *memoryStore) SetAgentJobEnabled(ctx context.Context, id uint64, enabled bool) error {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	j, ok := m.agentJobs[id]
	if !ok {
		return db.ErrNotFound
	}
	j.IsEnabled = enabled
	m.agentJobs[id] = j
	return nil
}

func (m *memoryStore) ClaimDueAgentJobs(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]db.AgentScheduledJobRecord, error) {
	return nil, nil
}

func (m *memoryStore) TryLockAgentJobByKey(ctx context.Context, siteID uint64, jobKey, workerID string, lease time.Duration) (db.AgentScheduledJobRecord, bool, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	for id, j := range m.agentJobs {
		if j.SiteID == siteID && j.JobKey == jobKey {
			if j.LockedUntil != nil && j.LockedUntil.After(time.Now().UTC()) {
				return j, false, nil
			}
			lu := time.Now().UTC().Add(lease)
			j.LockedUntil = &lu
			j.LockOwner = workerID
			j.LastStatus = "running"
			m.agentJobs[id] = j
			return j, true, nil
		}
	}
	return db.AgentScheduledJobRecord{}, false, db.ErrNotFound
}

func (m *memoryStore) CreateAgentJobExecution(ctx context.Context, in db.AgentJobExecutionInput) (db.AgentJobExecutionRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	m.seqCounter++
	rec := db.AgentJobExecutionRecord{
		ID: m.seqCounter, JobID: in.JobID, SiteID: in.SiteID, JobKey: in.JobKey,
		TriggerType: in.TriggerType, Status: in.Status, WorkerID: in.WorkerID, StartedAt: time.Now().UTC(),
	}
	m.agentExecs = append(m.agentExecs, rec)
	return rec, nil
}

func (m *memoryStore) FinishAgentJobExecution(ctx context.Context, execID, jobID uint64, status string, nextRunAt time.Time, summaryJSON, notes, errMsg string, durationMS uint32) error {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	for i := range m.agentExecs {
		if m.agentExecs[i].ID == execID {
			now := time.Now().UTC()
			m.agentExecs[i].Status = status
			m.agentExecs[i].SummaryJSON = summaryJSON
			m.agentExecs[i].Notes = notes
			m.agentExecs[i].ErrorMessage = errMsg
			m.agentExecs[i].FinishedAt = &now
		}
	}
	if j, ok := m.agentJobs[jobID]; ok {
		j.LastStatus = status
		j.LastSummary = notes
		j.NextRunAt = nextRunAt
		j.LockedUntil = nil
		j.LockOwner = ""
		m.agentJobs[jobID] = j
	}
	return nil
}

func (m *memoryStore) ListAgentJobExecutions(ctx context.Context, siteID uint64, limit int) ([]db.AgentJobExecutionRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	return append([]db.AgentJobExecutionRecord{}, m.agentExecs...), nil
}

func (m *memoryStore) CreateAgentPlan(ctx context.Context, in db.AgentPlanInput) (db.AgentPlanRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	m.seqCounter++
	rec := db.AgentPlanRecord{
		ID: m.seqCounter, SiteID: in.SiteID, PlanType: in.PlanType, Title: in.Title,
		Summary: in.Summary, TasksGenerated: in.TasksGenerated, GeneratedBy: in.GeneratedBy, Status: "active", CreatedAt: time.Now().UTC(),
	}
	m.agentPlans = append(m.agentPlans, rec)
	return rec, nil
}

func (m *memoryStore) ListAgentPlans(ctx context.Context, siteID uint64, limit int) ([]db.AgentPlanRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	return append([]db.AgentPlanRecord{}, m.agentPlans...), nil
}

func (m *memoryStore) EnqueueAgentTask(ctx context.Context, in db.AgentTaskInput) (db.AgentTaskRecord, bool, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	for _, ex := range m.agentTasks {
		if ex.SiteID == in.SiteID && ex.IdempotencyKey == in.IdempotencyKey {
			return ex, false, nil
		}
	}
	m.seqCounter++
	rec := db.AgentTaskRecord{
		ID: m.seqCounter, SiteID: in.SiteID, PlanID: in.PlanID, IdempotencyKey: in.IdempotencyKey,
		SourceType: in.SourceType, ActionCategory: in.ActionCategory, Title: in.Title, Description: in.Description,
		Evidence: in.Evidence, AffectedURLsJSON: in.AffectedURLsJSON, RiskLevel: in.RiskLevel,
		Status: in.Status, RollbackPlan: in.RollbackPlan, MaxAttempts: in.MaxAttempts, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	m.agentTasks[rec.ID] = rec
	return rec, true, nil
}

func (m *memoryStore) ClaimDueAgentTasks(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]db.AgentTaskRecord, error) {
	return nil, nil
}

func (m *memoryStore) RecoverExpiredAgentLocks(ctx context.Context, now time.Time) (int64, error) {
	return 0, nil
}

func (m *memoryStore) ListAgentTasks(ctx context.Context, filter db.AgentTaskFilter) ([]db.AgentTaskRecord, int64, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	out := []db.AgentTaskRecord{}
	for _, t := range m.agentTasks {
		if t.SiteID == filter.SiteID && (filter.Status == "" || t.Status == filter.Status) {
			out = append(out, t)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) GetAgentTaskByID(ctx context.Context, id uint64) (db.AgentTaskRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	t, ok := m.agentTasks[id]
	if !ok {
		return db.AgentTaskRecord{}, db.ErrNotFound
	}
	return t, nil
}

func (m *memoryStore) HasRecentTaskByIdempotency(ctx context.Context, siteID uint64, key string, cooldown time.Duration) (bool, string, error) {
	return false, "", nil
}

func (m *memoryStore) RecordTaskAttemptStart(ctx context.Context, taskID uint64, attempt uint8, workerID string) (uint64, error) {
	return 1, nil
}

func (m *memoryStore) FinishTaskAttemptAndUpdateTask(ctx context.Context, attemptID, taskID uint64, attemptStatus, taskStatus string, backoffSec uint32, nextAttempt *time.Time, errMsg, detailsJSON string) error {
	return nil
}

func (m *memoryStore) UpdateAgentTaskStatus(ctx context.Context, taskID uint64, status, lastError string) error {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	t, ok := m.agentTasks[taskID]
	if !ok {
		return db.ErrNotFound
	}
	t.Status = status
	t.LastError = lastError
	m.agentTasks[taskID] = t
	return nil
}

func (m *memoryStore) ListAgentTaskAttempts(ctx context.Context, taskID uint64) ([]db.AgentTaskAttemptRecord, error) {
	return m.agentAttempts[taskID], nil
}

func (m *memoryStore) CreateAgentApproval(ctx context.Context, in db.AgentApprovalInput) (db.AgentApprovalRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	m.seqCounter++
	rec := db.AgentApprovalRecord{
		ID: m.seqCounter, SiteID: in.SiteID, TaskID: in.TaskID, ApprovalNonce: in.ApprovalNonce,
		Title: in.Title, RiskLevel: in.RiskLevel, ActionCategory: in.ActionCategory, Evidence: in.Evidence,
		RollbackPlan: in.RollbackPlan, Status: "pending", RequestedAt: time.Now().UTC(),
	}
	m.agentApprovals[rec.ID] = rec
	return rec, nil
}

func (m *memoryStore) GetAgentApprovalByID(ctx context.Context, id uint64) (db.AgentApprovalRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	a, ok := m.agentApprovals[id]
	if !ok {
		return db.AgentApprovalRecord{}, db.ErrNotFound
	}
	return a, nil
}

func (m *memoryStore) ListAgentApprovals(ctx context.Context, siteID uint64, status string, limit int) ([]db.AgentApprovalRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	out := []db.AgentApprovalRecord{}
	for _, a := range m.agentApprovals {
		if a.SiteID == siteID && (status == "" || a.Status == status) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (m *memoryStore) DecideAgentApproval(ctx context.Context, id uint64, approved bool, userID uint64, note string) (db.AgentApprovalRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	a, ok := m.agentApprovals[id]
	if !ok {
		return db.AgentApprovalRecord{}, db.ErrNotFound
	}
	if a.Status != "pending" {
		return db.AgentApprovalRecord{}, fmt.Errorf("%w: already finalized", db.ErrConflict)
	}
	now := time.Now().UTC()
	if approved {
		a.Status = "approved"
	} else {
		a.Status = "rejected"
	}
	a.DecidedBy = &userID
	a.DecisionNote = note
	a.DecidedAt = &now
	m.agentApprovals[id] = a
	return a, nil
}

func (m *memoryStore) ConsumeApprovedNonce(ctx context.Context, approvalID uint64, nonce string) (bool, error) {
	return true, nil
}

func (m *memoryStore) InsertAgentDecision(ctx context.Context, in db.AgentDecisionInput) error {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	m.seqCounter++
	m.agentDecisions = append(m.agentDecisions, db.AgentDecisionRecord{
		ID: m.seqCounter, SiteID: in.SiteID, TaskID: in.TaskID, DecisionType: in.DecisionType,
		Outcome: in.Outcome, Rationale: in.Rationale, PolicyRule: in.PolicyRule, RiskLevel: in.RiskLevel,
		ActorType: in.ActorType, CreatedAt: time.Now().UTC(),
	})
	return nil
}

func (m *memoryStore) ListAgentDecisions(ctx context.Context, siteID uint64, limit int) ([]db.AgentDecisionRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.ensurePhase5Maps()
	return append([]db.AgentDecisionRecord{}, m.agentDecisions...), nil
}

func (m *memoryStore) CreateGitHubChange(ctx context.Context, in db.GitHubChangeInput) (db.GitHubChangeRecord, error) {
	return db.GitHubChangeRecord{}, nil
}
func (m *memoryStore) UpdateGitHubChangeVerification(ctx context.Context, id uint64, ciStatus, deployStatus, notes, afterSnapshotJSON string, verifiedAt *time.Time) error {
	return nil
}
func (m *memoryStore) UpdateGitHubChangeMerged(ctx context.Context, id uint64, mergedSHA, deployStatus, notes string) error {
	return nil
}
func (m *memoryStore) ListGitHubChanges(ctx context.Context, siteID uint64, limit int) ([]db.GitHubChangeRecord, error) {
	return m.agentChanges, nil
}
func (m *memoryStore) CountRecentGitHubChanges(ctx context.Context, siteID uint64, since time.Time) (int64, error) {
	return 0, nil
}
func (m *memoryStore) CreateChangeImpact(ctx context.Context, in db.ChangeImpactInput) (db.ChangeImpactRecord, error) {
	return db.ChangeImpactRecord{}, nil
}
func (m *memoryStore) ListChangeImpacts(ctx context.Context, siteID uint64, limit int) ([]db.ChangeImpactRecord, error) {
	return m.agentImpacts, nil
}
func (m *memoryStore) UpdateChangeImpactEvaluation(ctx context.Context, id uint64, observedJSON, gscBeforeJSON, gscAfterJSON string, regressed bool, outcome, notes string) error {
	return nil
}
func (m *memoryStore) RecordLLMUsage(ctx context.Context, in db.LLMUsageInput) error {
	return nil
}
func (m *memoryStore) GetDailyLLMUsageSummary(ctx context.Context, usageDate time.Time) (db.LLMUsageSummary, error) {
	return db.LLMUsageSummary{UsageDate: usageDate.UTC().Format("2006-01-02")}, nil
}
func (m *memoryStore) UpsertWorkerHeartbeat(ctx context.Context, rec db.WorkerHeartbeatRecord) error {
	m.agentHB = &rec
	return nil
}
func (m *memoryStore) GetLatestWorkerHeartbeat(ctx context.Context) (db.WorkerHeartbeatRecord, error) {
	if m.agentHB == nil {
		return db.WorkerHeartbeatRecord{}, db.ErrNotFound
	}
	return *m.agentHB, nil
}

func TestPhase5AgentAPIsRBACAndSecretRedaction(t *testing.T) {
	store := newMemoryStore()
	store.sites = append(store.sites, db.SiteRecord{
		ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com", DisplayName: "Macwell", IsPrimary: true,
	})
	cfg := testConfig()
	cfg.GitHubToken = "ghp_supersecret_do_not_expose"
	cfg.WebsiteRepoOwner = "savangajera7"
	cfg.WebsiteRepoName = "macwell"
	cfg.WebsiteRepoToken = "ghp_websitesecret_do_not_expose"
	cfg.LiteLLMAPIKey = "sk-litellm-supersecret"
	cfg.LiteLLMBaseURL = "https://api.groq.com/openai/v1"
	cfg.LiteLLMModel = "llama-3.3-70b-versatile"
	cfg.AIReviewerBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	cfg.AIReviewerAPIKey = "AIzaReviewerSuperSecret"
	cfg.AIReviewerModel = "gemini-2.5-flash"
	cfg.GitHubOwner = "Macwell-Technologies"
	cfg.GitHubRepo = "macwell-seo-platform"
	cfg.GitHubBaseBranch = "main"
	cfg.AgentTimezone = "Asia/Kolkata"

	handler := NewRouter(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), store)
	loginAs := func(email, pass string) *http.Cookie {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"`+email+`","password":"`+pass+`"}`))
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("login failed for %s: %d", email, res.Code)
		}
		return res.Result().Cookies()[0]
	}
	adminCookie := loginAs("admin@macwelltechnologies.com", "AdminSecretPass123!")
	viewerCookie := loginAs("viewer@macwelltechnologies.com", "ViewerSecretPass123!")

	// 1. Agent status + integration status must never leak secrets
	for _, ep := range []string{"/api/v1/agent/status", "/api/v1/agent/github/status", "/api/v1/agent/website-repo/status", "/api/v1/agent/llm/status", "/api/v1/agent/schedules", "/api/v1/integrations/status"} {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d body=%s", ep, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), cfg.GitHubToken) || strings.Contains(rec.Body.String(), cfg.WebsiteRepoToken) || strings.Contains(rec.Body.String(), cfg.LiteLLMAPIKey) || strings.Contains(rec.Body.String(), cfg.AIReviewerAPIKey) {
			t.Fatalf("credential leaked in %s response!", ep)
		}
	}

	// 2. RBAC: Viewer cannot mutate agent config or create tasks or decide approvals
	reqV := httptest.NewRequest(http.MethodPatch, "/api/v1/agent/config", bytes.NewBufferString(`{"auto_execute_low_risk":true}`))
	reqV.Header.Set("Content-Type", "application/json")
	reqV.AddCookie(viewerCookie)
	recV := httptest.NewRecorder()
	handler.ServeHTTP(recV, reqV)
	if recV.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for viewer PATCH /agent/config, got %d", recV.Code)
	}

	// 3. Admin creates high-risk approval directly and approves it once; 2nd decide must 409 Conflict
	createdApp, err := store.CreateAgentApproval(context.Background(), db.AgentApprovalInput{
		SiteID: 1, TaskID: 1, ApprovalNonce: "nonce-1", Title: "Approve Test", RiskLevel: "high",
		ActionCategory: "delete_page", Evidence: "test", RollbackPlan: "revert",
	})
	if err != nil {
		t.Fatalf("CreateAgentApproval failed: %v", err)
	}
	appEndpoint := fmt.Sprintf("/api/v1/agent/approvals/%d/decide", createdApp.ID)
	reqA := httptest.NewRequest(http.MethodPost, appEndpoint, bytes.NewBufferString(`{"approved":true,"note":"looks good"}`))
	reqA.Header.Set("Content-Type", "application/json")
	reqA.AddCookie(adminCookie)
	recA := httptest.NewRecorder()
	handler.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusOK {
		t.Fatalf("admin decide approval failed: %d body=%s", recA.Code, recA.Body.String())
	}
	reqReplay := httptest.NewRequest(http.MethodPost, appEndpoint, bytes.NewBufferString(`{"approved":true,"note":"replay"}`))
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.AddCookie(adminCookie)
	recReplay := httptest.NewRecorder()
	handler.ServeHTTP(recReplay, reqReplay)
	if recReplay.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on replay decide approval, got %d", recReplay.Code)
	}

	// 4. Task enqueue by admin
	reqT := httptest.NewRequest(http.MethodPost, "/api/v1/agent/tasks", bytes.NewBufferString(`{"site_id":1,"action_category":"meta_title","title":"Update home title","description":"Clarify value prop","evidence":"Title missing service keywords"}`))
	reqT.Header.Set("Content-Type", "application/json")
	reqT.AddCookie(adminCookie)
	recT := httptest.NewRecorder()
	handler.ServeHTTP(recT, reqT)
	if recT.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/agent/tasks failed: %d body=%s", recT.Code, recT.Body.String())
	}
	var tResp map[string]any
	_ = json.Unmarshal(recT.Body.Bytes(), &tResp)
	if tResp["created"] != true {
		t.Fatalf("expected created=true, got %+v", tResp)
	}

	// 5. Admin updates full autonomy toggles (peer review, auto-merge, auto-discover competitors)
	reqCfg := httptest.NewRequest(http.MethodPatch, "/api/v1/agent/config?site_id=1", bytes.NewBufferString(`{"require_peer_review":true,"auto_merge_low_risk_pr":true,"auto_discover_competitors":true}`))
	reqCfg.Header.Set("Content-Type", "application/json")
	reqCfg.AddCookie(adminCookie)
	recCfg := httptest.NewRecorder()
	handler.ServeHTTP(recCfg, reqCfg)
	if recCfg.Code != http.StatusOK {
		t.Fatalf("PATCH /api/v1/agent/config failed: %d body=%s", recCfg.Code, recCfg.Body.String())
	}
	var cfgResp struct {
		Config db.AgentConfigRecord `json:"config"`
	}
	if err := json.Unmarshal(recCfg.Body.Bytes(), &cfgResp); err != nil {
		t.Fatalf("unmarshal config response failed: %v", err)
	}
	if !cfgResp.Config.RequirePeerReview || !cfgResp.Config.AutoMergeLowRiskPR || !cfgResp.Config.AutoDiscoverCompetitors {
		t.Fatalf("expected autonomy flags enabled, got %+v", cfgResp.Config)
	}

	// 6. RBAC: Viewer cannot call POST /api/v1/competitors/discover
	reqDiscV := httptest.NewRequest(http.MethodPost, "/api/v1/competitors/discover", bytes.NewBufferString(`{"site_id":1}`))
	reqDiscV.Header.Set("Content-Type", "application/json")
	reqDiscV.AddCookie(viewerCookie)
	recDiscV := httptest.NewRecorder()
	handler.ServeHTTP(recDiscV, reqDiscV)
	if recDiscV.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for viewer POST /competitors/discover, got %d", recDiscV.Code)
	}

	// 7. Social & Multi-Platform Publishing Hub: seeded channels + post creation + RBAC
	reqSC := httptest.NewRequest(http.MethodGet, "/api/v1/social/channels?site_id=1", nil)
	reqSC.AddCookie(adminCookie)
	recSC := httptest.NewRecorder()
	handler.ServeHTTP(recSC, reqSC)
	if recSC.Code != http.StatusOK || !strings.Contains(recSC.Body.String(), "google_business_profile") {
		t.Fatalf("GET /social/channels failed: %d body=%s", recSC.Code, recSC.Body.String())
	}

	reqSP := httptest.NewRequest(http.MethodPost, "/api/v1/social/posts", bytes.NewBufferString(`{"site_id":1,"title":"School ERP Launch","base_content":"Macwell Technologies delivers custom School ERP and WhatsApp CRM systems in Amreli, Gujarat.","link_url":"https://macwelltechnologies.com/work/school-erp","target_platforms":["google_business_profile","linkedin","clutch"],"publish_now":true}`))
	reqSP.Header.Set("Content-Type", "application/json")
	reqSP.AddCookie(adminCookie)
	recSP := httptest.NewRecorder()
	handler.ServeHTTP(recSP, reqSP)
	if recSP.Code != http.StatusCreated || !strings.Contains(recSP.Body.String(), `"ready_to_post"`) {
		t.Fatalf("POST /social/posts failed: %d body=%s", recSP.Code, recSP.Body.String())
	}
}

func (m *memoryStore) EnsureDefaultSocialChannels(ctx context.Context, siteID uint64) error {
	if m.socialChannels == nil {
		m.socialChannels = map[string]db.SocialChannelRecord{}
	}
	defaults := []struct{ plat, name, url, handle string }{
		{"google_business_profile", "Google Business Profile", "https://share.google/Oq9e4uSKqNqRT9cMF", "Macwell Technologies (Amreli)"},
		{"instagram", "Instagram", "https://www.instagram.com/macwelltechnologies/", "@macwelltechnologies"},
		{"facebook", "Facebook Page", "", "Macwell Technologies"},
		{"linkedin", "LinkedIn", "https://www.linkedin.com/company/macwelltechnologies/", "macwelltechnologies"},
		{"x", "X (Twitter)", "", "@macwelltech"},
		{"github", "GitHub", "https://github.com/Macwell-Technologies", "Macwell-Technologies"},
		{"clutch", "Clutch", "https://clutch.co/profile/macwell-technologies", "macwell-technologies"},
	}
	for _, d := range defaults {
		key := strconv.FormatUint(siteID, 10) + ":" + d.plat
		if _, ok := m.socialChannels[key]; !ok {
			m.seqCounter++
			m.socialChannels[key] = db.SocialChannelRecord{
				ID: m.seqCounter, SiteID: siteID, Platform: d.plat, DisplayName: d.name,
				ProfileURL: d.url, Handle: d.handle, PublishMode: "manual_copy", IsEnabled: true,
			}
		}
	}
	return nil
}

func (m *memoryStore) ListSocialChannels(ctx context.Context, siteID uint64) ([]db.SocialChannelRecord, error) {
	_ = m.EnsureDefaultSocialChannels(ctx, siteID)
	out := []db.SocialChannelRecord{}
	for _, ch := range m.socialChannels {
		if ch.SiteID == siteID {
			out = append(out, ch)
		}
	}
	return out, nil
}

func (m *memoryStore) GetSocialChannel(ctx context.Context, siteID uint64, platform string) (db.SocialChannelRecord, error) {
	key := strconv.FormatUint(siteID, 10) + ":" + platform
	if ch, ok := m.socialChannels[key]; ok {
		return ch, nil
	}
	return db.SocialChannelRecord{}, db.ErrNotFound
}

func (m *memoryStore) UpsertSocialChannel(ctx context.Context, in db.SocialChannelInput) (db.SocialChannelRecord, error) {
	_ = m.EnsureDefaultSocialChannels(ctx, in.SiteID)
	key := strconv.FormatUint(in.SiteID, 10) + ":" + in.Platform
	ch := m.socialChannels[key]
	if ch.ID == 0 {
		m.seqCounter++
		ch.ID = m.seqCounter
		ch.SiteID = in.SiteID
		ch.Platform = in.Platform
	}
	if in.DisplayName != "" {
		ch.DisplayName = in.DisplayName
	}
	ch.ProfileURL = in.ProfileURL
	ch.Handle = in.Handle
	ch.PublishMode = in.PublishMode
	ch.TargetIdentifier = in.TargetIdentifier
	ch.IsEnabled = in.IsEnabled
	if in.ConfigEncrypted != nil {
		ch.ConfigEncrypted = *in.ConfigEncrypted
		ch.HasAPIToken = *in.ConfigEncrypted != ""
	}
	m.socialChannels[key] = ch
	return ch, nil
}

func (m *memoryStore) UpdateSocialChannelPublishState(ctx context.Context, siteID uint64, platform, status, errMsg string, publishedAt *time.Time) error {
	key := strconv.FormatUint(siteID, 10) + ":" + platform
	if ch, ok := m.socialChannels[key]; ok {
		ch.LastStatus = status
		ch.LastError = errMsg
		ch.LastPublishedAt = publishedAt
		m.socialChannels[key] = ch
	}
	return nil
}

func (m *memoryStore) CreateSocialPost(ctx context.Context, in db.SocialPostInput) (db.SocialPostRecord, error) {
	m.seqCounter++
	rec := db.SocialPostRecord{
		ID: m.seqCounter, SiteID: in.SiteID, Title: in.Title, BaseContent: in.BaseContent,
		LinkURL: in.LinkURL, ImageURL: in.ImageURL, TargetPlatformsJSON: in.TargetPlatformsJSON,
		PlatformVariantsJSON: in.PlatformVariantsJSON, Status: in.Status,
	}
	m.socialPosts = append(m.socialPosts, rec)
	return rec, nil
}

func (m *memoryStore) GetSocialPost(ctx context.Context, id uint64) (db.SocialPostRecord, error) {
	for _, p := range m.socialPosts {
		if p.ID == id {
			return p, nil
		}
	}
	return db.SocialPostRecord{}, db.ErrNotFound
}

func (m *memoryStore) ListSocialPosts(ctx context.Context, siteID uint64, limit int) ([]db.SocialPostRecord, error) {
	var out []db.SocialPostRecord
	for _, p := range m.socialPosts {
		if p.SiteID == siteID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m *memoryStore) UpdateSocialPost(ctx context.Context, id uint64, status, peerStatus, peerNotes, variantsJSON, resultsJSON string, publishedAt *time.Time) (db.SocialPostRecord, error) {
	for i := range m.socialPosts {
		if m.socialPosts[i].ID == id {
			m.socialPosts[i].Status = status
			m.socialPosts[i].PeerReviewStatus = peerStatus
			m.socialPosts[i].PeerReviewNotes = peerNotes
			if variantsJSON != "" {
				m.socialPosts[i].PlatformVariantsJSON = variantsJSON
			}
			if resultsJSON != "" {
				m.socialPosts[i].PublishResultsJSON = resultsJSON
			}
			m.socialPosts[i].PublishedAt = publishedAt
			return m.socialPosts[i], nil
		}
	}
	return db.SocialPostRecord{}, db.ErrNotFound
}
