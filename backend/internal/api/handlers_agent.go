package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/monitor"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/policy"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type toggleScheduleRequest struct {
	IsEnabled bool `json:"is_enabled"`
}

type decideApprovalRequest struct {
	Approved bool   `json:"approved"`
	Note     string `json:"note" validate:"max=1000"`
}

type createAgentTaskRequest struct {
	SiteID         uint64   `json:"site_id" validate:"required,min=1"`
	ActionCategory string   `json:"action_category" validate:"required,max=64"`
	Title          string   `json:"title" validate:"required,min=3,max=255"`
	Description    string   `json:"description" validate:"required,min=3,max=4000"`
	Evidence       string   `json:"evidence" validate:"required,min=3,max=4000"`
	AffectedURLs   []string `json:"affected_urls"`
	RollbackPlan   string   `json:"rollback_plan" validate:"max=1000"`
}

func (s *Server) handleAgentStatus(w http.ResponseWriter, r *http.Request) {
	siteID, siteErr := s.resolveTargetSiteID(r)
	hb, hbErr := s.store.GetLatestWorkerHeartbeat(r.Context())
	var heartbeat *db.WorkerHeartbeatRecord
	if hbErr == nil {
		heartbeat = &hb
	}
	sys := monitor.SampleSystemMetrics(uint32(maxIntAPI(256, s.cfg.AgentMemoryLimitMB)), s.cfg.AgentCPULoadLimit) // #nosec G115 -- guarded >= 256

	var acfg *db.AgentConfigRecord
	var jobs []db.AgentScheduledJobRecord
	var nextScheduled *db.AgentScheduledJobRecord
	var lastSuccessExec *db.AgentJobExecutionRecord
	var pendingApprovals int
	var queueCounts = map[string]int{}

	if siteErr == nil {
		if site, err := s.store.GetSiteByID(r.Context(), siteID); err == nil {
			if cfgRec, err := s.agent.Scheduler.EnsureSiteDefaults(r.Context(), site, s.cfg.GitHubOwner, s.cfg.GitHubRepo, s.cfg.GitHubBaseBranch); err == nil {
				acfg = &cfgRec
			}
		}
		if jList, err := s.store.ListAgentScheduledJobs(r.Context(), siteID); err == nil {
			jobs = jList
			for i := range jobs {
				if !jobs[i].IsEnabled {
					continue
				}
				if nextScheduled == nil || jobs[i].NextRunAt.Before(nextScheduled.NextRunAt) {
					nextScheduled = &jobs[i]
				}
			}
		}
		if execs, err := s.store.ListAgentJobExecutions(r.Context(), siteID, 25); err == nil {
			for i := range execs {
				if execs[i].Status == "succeeded" || execs[i].Status == "noop" {
					lastSuccessExec = &execs[i]
					break
				}
			}
		}
		if apps, err := s.store.ListAgentApprovals(r.Context(), siteID, "pending", 100); err == nil {
			pendingApprovals = len(apps)
		}
		if tasks, _, err := s.store.ListAgentTasks(r.Context(), db.AgentTaskFilter{SiteID: siteID, Limit: 200}); err == nil {
			for _, t := range tasks {
				queueCounts[t.Status]++
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"site_id":                siteID,
		"agent_enabled_env":      s.cfg.AgentEnabled,
		"auto_publish_global":    s.cfg.AutoPublishEnabled,
		"timezone":               s.cfg.AgentTimezone,
		"worker_heartbeat":       heartbeat,
		"system_metrics":         sys,
		"agent_config":           acfg,
		"next_scheduled_job":     nextScheduled,
		"last_execution":         lastSuccessExec,
		"scheduled_jobs":         len(jobs),
		"pending_approvals":      pendingApprovals,
		"queue_counts":           queueCounts,
		"github_configured":      s.cfg.GitHubConfigured(),
		"litellm_configured":     s.cfg.LiteLLMConfigured(),
		"ai_reviewer_configured": s.agent != nil && s.agent.LLM != nil && s.agent.LLM.HasIndependentReviewer(),
		"ai_providers":           s.agent.LLM.ProvidersSummary(),
	})
}

func (s *Server) handleAgentHealth(w http.ResponseWriter, r *http.Request) {
	hb, err := s.store.GetLatestWorkerHeartbeat(r.Context())
	sys := monitor.SampleSystemMetrics(uint32(maxIntAPI(256, s.cfg.AgentMemoryLimitMB)), s.cfg.AgentCPULoadLimit) // #nosec G115 -- guarded >= 256
	resp := map[string]any{
		"agent_enabled":  s.cfg.AgentEnabled,
		"timezone":       s.cfg.AgentTimezone,
		"system_metrics": sys,
	}
	if err == nil {
		resp["worker_heartbeat"] = hb
		resp["worker_alive"] = time.Since(hb.LastHeartbeatAt) < 2*time.Minute && hb.Status != "stopped"
	} else {
		resp["worker_heartbeat"] = nil
		resp["worker_alive"] = false
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleGetAgentConfig(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"config": nil})
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), siteID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"config": nil})
		return
	}
	acfg, err := s.agent.Scheduler.EnsureSiteDefaults(r.Context(), site, s.cfg.GitHubOwner, s.cfg.GitHubRepo, s.cfg.GitHubBaseBranch)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load agent config")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"config":              acfg,
		"auto_publish_global": s.cfg.AutoPublishEnabled,
	})
}

func (s *Server) handleUpdateAgentConfig(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeError(w, r, http.StatusPreconditionFailed, "no_site", "Register a site before updating agent settings")
		return
	}
	var patch db.AgentConfigUpdate
	if details, err := decodeAndValidate(r, &patch); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	if patch.AuthorizedRepoOwner != nil && !strings.EqualFold(strings.TrimSpace(*patch.AuthorizedRepoOwner), s.cfg.GitHubOwner) {
		writeError(w, r, http.StatusBadRequest, "unauthorized_repo", "Authorized GitHub owner cannot differ from configured GITHUB_OWNER")
		return
	}
	if patch.AuthorizedRepoName != nil && !strings.EqualFold(strings.TrimSpace(*patch.AuthorizedRepoName), s.cfg.GitHubRepo) {
		writeError(w, r, http.StatusBadRequest, "unauthorized_repo", "Authorized GitHub repository cannot differ from configured GITHUB_REPO")
		return
	}

	user, _ := auth.UserFromContext(r.Context())
	updated, err := s.store.UpdateAgentConfig(r.Context(), siteID, patch, user.ID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update agent configuration")
		return
	}
	_ = s.store.InsertAgentDecision(r.Context(), db.AgentDecisionInput{
		SiteID: siteID, DecisionType: "config_update", Outcome: "updated",
		Rationale: "Administrator updated autonomous agent permissions/limits", PolicyRule: "admin_config_change",
		RiskLevel: "medium", ActorType: "admin", ActorUserID: &user.ID,
	})
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &siteID, "agent.config.update", "agent_config", strconv.FormatUint(siteID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"config": updated, "auto_publish_global": s.cfg.AutoPublishEnabled})
}

func (s *Server) handleListAgentSchedules(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"schedules": []any{}, "timezone": s.cfg.AgentTimezone})
		return
	}
	if site, err := s.store.GetSiteByID(r.Context(), siteID); err == nil {
		_, _ = s.agent.Scheduler.EnsureSiteDefaults(r.Context(), site, s.cfg.GitHubOwner, s.cfg.GitHubRepo, s.cfg.GitHubBaseBranch)
	}
	jobs, err := s.store.ListAgentScheduledJobs(r.Context(), siteID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load scheduled jobs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "timezone": s.cfg.AgentTimezone, "schedules": jobs})
}

func (s *Server) handleListAgentJobExecutions(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"executions": []any{}})
		return
	}
	limit := parseBoundedInt(r.URL.Query().Get("limit"), 40, 1, 200)
	execs, err := s.store.ListAgentJobExecutions(r.Context(), siteID, limit)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load job execution history")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "executions": execs})
}

func (s *Server) handleToggleAgentSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Schedule ID must be a positive integer")
		return
	}
	var req toggleScheduleRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	job, err := s.store.GetAgentScheduledJob(r.Context(), id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "not_found", "Scheduled job not found")
		return
	}
	if err := s.store.SetAgentJobEnabled(r.Context(), id, req.IsEnabled); err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to update schedule state")
		return
	}
	job.IsEnabled = req.IsEnabled
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &job.SiteID, "agent.schedule.toggle", "agent_scheduled_job", job.JobKey, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"schedule": job})
}

func (s *Server) handleRunAgentSchedule(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Schedule ID must be a positive integer")
		return
	}
	job, err := s.store.GetAgentScheduledJob(r.Context(), id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "not_found", "Scheduled job not found")
		return
	}
	execRec, locked, err := s.agent.Scheduler.RunManualJob(r.Context(), job.SiteID, job.JobKey, s.agent.HandleScheduledJob)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "manual_run_failed", err.Error())
		return
	}
	if !locked {
		writeError(w, r, http.StatusConflict, "job_locked", "Scheduled job is already running")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &job.SiteID, "agent.schedule.run", "agent_scheduled_job", job.JobKey, clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"execution": execRec})
}

func (s *Server) handleListAgentTasks(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"tasks": []any{}, "total": 0})
		return
	}
	q := r.URL.Query()
	limit := parseBoundedInt(q.Get("limit"), 50, 1, 200)
	offset := parseBoundedInt(q.Get("offset"), 0, 0, 10000)
	tasks, total, err := s.store.ListAgentTasks(r.Context(), db.AgentTaskFilter{
		SiteID: siteID, Status: q.Get("status"), RiskLevel: q.Get("risk"), Limit: limit, Offset: offset,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load agent tasks")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "tasks": tasks, "total": total, "limit": limit, "offset": offset})
}

func (s *Server) handleGetAgentTask(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Task ID must be a positive integer")
		return
	}
	task, err := s.store.GetAgentTaskByID(r.Context(), id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "not_found", "Agent task not found")
		return
	}
	attempts, _ := s.store.ListAgentTaskAttempts(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"task": task, "attempts": attempts})
}

func (s *Server) handleCreateAgentTask(w http.ResponseWriter, r *http.Request) {
	var req createAgentTaskRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	risk := policy.ClassifyAction(req.ActionCategory, len(req.AffectedURLs))
	urls := req.AffectedURLs
	if urls == nil {
		urls = []string{}
	}
	urlsJSON, _ := json.Marshal(urls)
	rb := strings.TrimSpace(req.RollbackPlan)
	if rb == "" {
		rb = "Revert isolated Git branch/PR if live probe detects any regression"
	}
	idem := crypto.HashTokenSHA256(strconv.FormatUint(site.ID, 10) + "|manual|" + req.ActionCategory + "|" + req.Title)

	task, created, err := s.store.EnqueueAgentTask(r.Context(), db.AgentTaskInput{
		SiteID:             site.ID,
		IdempotencyKey:     idem,
		SourceType:         "manual",
		ActionCategory:     req.ActionCategory,
		Title:              req.Title,
		Description:        req.Description,
		Evidence:           req.Evidence,
		AffectedURLsJSON:   string(urlsJSON),
		Confidence:         1.0,
		Severity:           "medium",
		PriorityScore:      70,
		EstimatedEffort:    "medium",
		RiskLevel:          risk,
		RequiredPermission: "policy_evaluated",
		RollbackPlan:       rb,
		Status:             "queued",
		MaxAttempts:        3,
		CreatedBy:          &user.ID,
	})
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to enqueue task")
		return
	}
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "agent.task.enqueue", "agent_task", strconv.FormatUint(task.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusCreated, map[string]any{"task": task, "created": created})
}

func (s *Server) handleCancelAgentTask(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Task ID must be a positive integer")
		return
	}
	task, err := s.store.GetAgentTaskByID(r.Context(), id)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "not_found", "Agent task not found")
		return
	}
	if err := s.store.UpdateAgentTaskStatus(r.Context(), id, "cancelled", "cancelled by operator"); err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to cancel task")
		return
	}
	task.Status = "cancelled"
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &task.SiteID, "agent.task.cancel", "agent_task", strconv.FormatUint(id, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

func (s *Server) handleListAgentPlans(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"plans": []any{}})
		return
	}
	plans, err := s.store.ListAgentPlans(r.Context(), siteID, 20)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to list agent plans")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "plans": plans})
}

func (s *Server) handleGenerateAgentPlan(w http.ResponseWriter, r *http.Request) {
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}
	acfg, err := s.agent.Scheduler.EnsureSiteDefaults(r.Context(), site, s.cfg.GitHubOwner, s.cfg.GitHubRepo, s.cfg.GitHubBaseBranch)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load agent config")
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	sum, err := s.agent.Planner.BuildAndEnqueuePlan(r.Context(), site, acfg, "ad_hoc", &user.ID)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "plan_failed", "Failed to generate improvement plan")
		return
	}
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "agent.plan.generate", "agent_plan", strconv.FormatUint(sum.PlanID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"summary": sum})
}

func (s *Server) handleListAgentDecisions(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"decisions": []any{}})
		return
	}
	limit := parseBoundedInt(r.URL.Query().Get("limit"), 50, 1, 200)
	decs, err := s.store.ListAgentDecisions(r.Context(), siteID, limit)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load agent decisions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "decisions": decs})
}

func (s *Server) handleListAgentApprovals(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"approvals": []any{}})
		return
	}
	status := r.URL.Query().Get("status")
	apps, err := s.store.ListAgentApprovals(r.Context(), siteID, status, 50)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to load approvals")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "approvals": apps})
}

func (s *Server) handleDecideAgentApproval(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUint64Param(r, "id")
	if !ok {
		writeError(w, r, http.StatusBadRequest, "invalid_id", "Approval ID must be a positive integer")
		return
	}
	var req decideApprovalRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	user, _ := auth.UserFromContext(r.Context())
	decided, err := s.store.DecideAgentApproval(r.Context(), id, req.Approved, user.ID, req.Note)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, r, http.StatusNotFound, "not_found", "Approval request not found")
			return
		}
		if errors.Is(err, db.ErrConflict) {
			writeError(w, r, http.StatusConflict, "approval_conflict", err.Error())
			return
		}
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to record approval decision")
		return
	}

	outcome := "rejected"
	if req.Approved {
		outcome = "approved"
	}
	_ = s.store.InsertAgentDecision(r.Context(), db.AgentDecisionInput{
		SiteID: decided.SiteID, TaskID: &decided.TaskID, DecisionType: "human_approval",
		Outcome: outcome, Rationale: "Human decision: " + strings.TrimSpace(req.Note),
		PolicyRule: "explicit_admin_decision", RiskLevel: decided.RiskLevel, ActorType: "admin", ActorUserID: &user.ID,
	})
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &decided.SiteID, "agent.approval."+outcome, "agent_approval", strconv.FormatUint(id, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"approval": decided})
}

func (s *Server) handleListAgentChanges(w http.ResponseWriter, r *http.Request) {
	siteID, err := s.resolveTargetSiteID(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"changes": []any{}, "impacts": []any{}})
		return
	}
	changes, err := s.store.ListGitHubChanges(r.Context(), siteID, 40)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "internal_error", "Failed to list change executions")
		return
	}
	impacts, _ := s.store.ListChangeImpacts(r.Context(), siteID, 40)
	writeJSON(w, http.StatusOK, map[string]any{"site_id": siteID, "changes": changes, "impacts": impacts})
}

func (s *Server) handleVerifyAgentChanges(w http.ResponseWriter, r *http.Request) {
	var req siteActionRequest
	if details, err := decodeAndValidate(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "validation_error", err.Error(), details...)
		return
	}
	site, err := s.store.GetSiteByID(r.Context(), req.SiteID)
	if err != nil {
		writeError(w, r, http.StatusNotFound, "site_not_found", "Site not found")
		return
	}
	verified, err := s.agent.Executor.VerifyPendingChanges(r.Context(), site)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "verify_failed", "Failed to verify pending deployments")
		return
	}
	evaluated, _ := s.agent.Monitor.EvaluatePendingImpacts(r.Context(), site)
	user, _ := auth.UserFromContext(r.Context())
	_ = s.store.InsertActivityLog(r.Context(), &user.ID, &site.ID, "agent.changes.verify", "site", strconv.FormatUint(site.ID, 10), clientIP(r), "")
	writeJSON(w, http.StatusOK, map[string]any{"changes_checked": verified, "impacts_evaluated": evaluated})
}

func (s *Server) handleAgentGitHubStatus(w http.ResponseWriter, r *http.Request) {
	st := s.agent.GitHub.InspectRepo(r.Context(), s.cfg.GitHubOwner, s.cfg.GitHubRepo, s.cfg.GitHubBaseBranch)
	writeJSON(w, http.StatusOK, map[string]any{"github": st})
}

func (s *Server) handleAgentWebsiteRepoStatus(w http.ResponseWriter, r *http.Request) {
	st := s.agent.Website.Inspect(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"website_repo": st})
}

func (s *Server) handleAgentLLMStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"litellm": s.agent.LLM.Status(r.Context())})
}

func maxIntAPI(a, b int) int {
	if a > b {
		return a
	}
	return b
}
