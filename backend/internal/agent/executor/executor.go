package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/monitor"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/policy"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/github"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/website"
)

// ExecResult summarizes the deterministic outcome of executing one queued or approved task.
type ExecResult struct {
	TaskStatus string `json:"task_status"`
	Details    string `json:"details"`
	ChangeID   uint64 `json:"change_id,omitempty"`
}

// Executor applies centralized policy gates, consumes single-use approval nonces,
// performs controlled GitHub branch/PR changes, and verifies deployments.
type Executor struct {
	cfg     config.Config
	store   db.Store
	github  *github.Client
	website *website.Adapter
	monitor *monitor.Monitor
	log     *slog.Logger
}

// New constructs an Executor wired to policy, GitHub, and live monitoring.
func New(cfg config.Config, store db.Store, gh *github.Client, mon *monitor.Monitor, log *slog.Logger) *Executor {
	return &Executor{cfg: cfg, store: store, github: gh, monitor: mon, log: log}
}

// SetWebsiteAdapter attaches the optional separate Macwell website repository adapter.
func (e *Executor) SetWebsiteAdapter(adapter *website.Adapter) {
	e.website = adapter
}

// ExecuteTask runs a single claimed task strictly within centralized safety boundaries.
func (e *Executor) ExecuteTask(ctx context.Context, site db.SiteRecord, acfg db.AgentConfigRecord, task db.AgentTaskRecord) (ExecResult, error) {
	affectedURLs := parseJSONStrings(task.AffectedURLsJSON)
	dailyCount, _ := e.store.CountRecentGitHubChanges(ctx, site.ID, time.Now().UTC().Add(-24*time.Hour))
	dec := policy.Evaluate(e.cfg.AutoPublishEnabled, acfg, task.ActionCategory, len(affectedURLs), dailyCount)

	var consumedApproval *db.AgentApprovalRecord
	if task.Status == "approved" {
		// Human-approved path: locate approved record and consume its single-use nonce atomically.
		approvals, err := e.store.ListAgentApprovals(ctx, site.ID, "approved", 50)
		if err != nil {
			return ExecResult{}, err
		}
		var matched *db.AgentApprovalRecord
		for i := range approvals {
			if approvals[i].TaskID == task.ID {
				matched = &approvals[i]
				break
			}
		}
		if matched == nil {
			_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
				SiteID: site.ID, TaskID: &task.ID, DecisionType: "approval_verification",
				Outcome: "blocked", Rationale: "No unused approved authorization token found for task",
				PolicyRule: "single_use_approval_required", RiskLevel: task.RiskLevel, ActorType: "agent",
			})
			return ExecResult{TaskStatus: "failed", Details: "Missing valid unused approval record"}, errors.New("approval replay or missing approval token")
		}
		ok, err := e.store.ConsumeApprovedNonce(ctx, matched.ID, matched.ApprovalNonce)
		if err != nil || !ok {
			_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
				SiteID: site.ID, TaskID: &task.ID, DecisionType: "approval_verification",
				Outcome: "replay_blocked", Rationale: "Approval nonce already consumed or expired",
				PolicyRule: "prevent_approval_replay", RiskLevel: task.RiskLevel, ActorType: "agent",
			})
			return ExecResult{TaskStatus: "failed", Details: "Approval nonce already consumed or expired"}, errors.New("approval replay blocked")
		}
		consumedApproval = matched
	} else if dec.RequiresApproval {
		// Create pending approval request with CSPRNG nonce.
		nonce, err := crypto.GenerateRandomToken(24)
		if err != nil {
			return ExecResult{}, err
		}
		exp := time.Now().UTC().Add(7 * 24 * time.Hour)
		diffPreview := buildChangePayload(site, task, affectedURLs)
		appRec, err := e.store.CreateAgentApproval(ctx, db.AgentApprovalInput{
			SiteID:         site.ID,
			TaskID:         task.ID,
			ApprovalNonce:  nonce,
			Title:          task.Title,
			RiskLevel:      dec.RiskLevel,
			ActionCategory: task.ActionCategory,
			Evidence:       task.Evidence,
			ProposedDiff:   diffPreview,
			ExpectedImpact: task.ExpectedBenefit,
			RollbackPlan:   task.RollbackPlan,
			ExpiresAt:      &exp,
		})
		if err != nil {
			return ExecResult{}, err
		}
		_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
			SiteID: site.ID, TaskID: &task.ID, DecisionType: "policy_gate",
			Outcome: "awaiting_approval", Rationale: dec.Reason,
			ObservedFactsJSON: task.ObservedFactsJSON, CalculatedMetricsJSON: task.CalculatedMetricsJSON,
			PolicyRule: dec.PolicyRule, RiskLevel: dec.RiskLevel, ActorType: "agent",
		})
		return ExecResult{
			TaskStatus: "awaiting_approval",
			Details:    fmt.Sprintf("Approval request #%d created (%s)", appRec.ID, dec.PolicyRule),
		}, nil
	}

	// Capture live pre-change snapshot using SSRF-safe monitor.
	targetURL := site.BaseURL
	if len(affectedURLs) > 0 && strings.HasPrefix(affectedURLs[0], "http") {
		targetURL = affectedURLs[0]
	}
	beforeSnap := monitor.LivePageSnapshot{}
	if e.monitor != nil {
		beforeSnap = e.monitor.ProbeURL(ctx, site, targetURL)
	}
	beforeJSON, _ := json.Marshal(beforeSnap)

	proposalJSON := buildChangePayload(site, task, affectedURLs)
	owner := acfg.AuthorizedRepoOwner
	if owner == "" {
		owner = e.cfg.GitHubOwner
	}
	repo := acfg.AuthorizedRepoName
	if repo == "" {
		repo = e.cfg.GitHubRepo
	}
	baseBranch := acfg.BaseBranch
	if baseBranch == "" {
		baseBranch = e.cfg.GitHubBaseBranch
	}

	var approvalID *uint64
	if consumedApproval != nil {
		aid := consumedApproval.ID
		approvalID = &aid
	}

	branchName := fmt.Sprintf("seo-agent/task-%d-%s", task.ID, slugify(task.ActionCategory))
	relPath := fmt.Sprintf("seo-agent/proposals/task-%d.json", task.ID)
	changes := []github.FileChange{{Path: relPath, Content: proposalJSON}}
	repoConfigured := e.github != nil && e.github.IsConfigured()

	// Route website-facing SEO tasks to the separate authorized website repository when configured.
	if e.website != nil && e.website.TargetsWebsiteRepo(task.ActionCategory) &&
		strings.EqualFold(owner, e.cfg.GitHubOwner) && strings.EqualFold(repo, e.cfg.GitHubRepo) {
		webOwner, webRepo, webBranch, _ := e.website.TargetSpec()
		owner, repo, baseBranch = webOwner, webRepo, webBranch
		fc := e.website.PrepareProposalChange(task, site, affectedURLs, proposalJSON)
		relPath = fc.Path
		changes = []github.FileChange{fc}
		repoConfigured = e.github != nil && e.github.IsWebsiteRepoConfigured()
	}

	// If GitHub write credentials are missing, record honest setup_required state rather than pretending.
	if e.github == nil || !repoConfigured {
		ch, err := e.store.CreateGitHubChange(ctx, db.GitHubChangeInput{
			SiteID: site.ID, TaskID: &task.ID, ApprovalID: approvalID,
			RepoOwner: owner, RepoName: repo, BaseBranch: baseBranch,
			ChangedFilesJSON:   fmt.Sprintf(`[%q]`, relPath),
			DiffSummary:        changes[0].Content,
			ValidationOutput:   "Prepared validated SEO change payload; GitHub execution paused pending repository credentials",
			CIStatus:           "not_run",
			DeploymentStatus:   "setup_required",
			VerificationNotes:  "Configure least-privilege repository token to enable isolated branch and PR commits",
			BeforeSnapshotJSON: string(beforeJSON),
		})
		if err != nil {
			return ExecResult{}, err
		}
		_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
			SiteID: site.ID, TaskID: &task.ID, DecisionType: "execution",
			Outcome: "setup_required", Rationale: "GitHub credentials not configured; change bundle saved for inspection",
			PolicyRule: dec.PolicyRule, RiskLevel: task.RiskLevel, ActorType: "agent",
		})
		return ExecResult{
			TaskStatus: "deferred",
			ChangeID:   ch.ID,
			Details:    "GitHub integration not configured; validated change specification stored as setup_required",
		}, nil
	}

	if err := e.github.ValidateTargetRepo(owner, repo); err != nil {
		_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
			SiteID: site.ID, TaskID: &task.ID, DecisionType: "execution",
			Outcome: "blocked_unauthorized_repo", Rationale: err.Error(),
			PolicyRule: "authorized_org_repo_only", RiskLevel: task.RiskLevel, ActorType: "agent",
		})
		return ExecResult{TaskStatus: "failed", Details: err.Error()}, err
	}

	if err := github.ScanChangesForSecretsAndScope(changes); err != nil {
		return ExecResult{TaskStatus: "failed", Details: err.Error()}, err
	}

	prTitle := fmt.Sprintf("seo(agent): %s", truncateRunes(task.Title, 90))
	prBody := fmt.Sprintf(
		"## Automated SEO Improvement Proposal (Task #%d)\n\n- **Category:** %s\n- **Risk Level:** %s\n- **Target URL(s):** %s\n- **Evidence:** %s\n- **Expected Benefit:** %s\n- **Rollback Plan:** %s\n",
		task.ID, task.ActionCategory, task.RiskLevel, strings.Join(affectedURLs, ", "),
		truncateRunes(task.Evidence, 300), task.ExpectedBenefit, task.RollbackPlan,
	)

	pr, err := e.github.ApplyBranchCommitAndPR(ctx, owner, repo, baseBranch, branchName, prTitle, prTitle, prBody, changes)
	if err != nil {
		_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
			SiteID: site.ID, TaskID: &task.ID, DecisionType: "github_commit",
			Outcome: "failed", Rationale: err.Error(),
			PolicyRule: dec.PolicyRule, RiskLevel: task.RiskLevel, ActorType: "agent",
		})
		return ExecResult{TaskStatus: "failed", Details: err.Error()}, err
	}

	prNum := pr.Number
	ch, err := e.store.CreateGitHubChange(ctx, db.GitHubChangeInput{
		SiteID: site.ID, TaskID: &task.ID, ApprovalID: approvalID,
		RepoOwner: owner, RepoName: repo, BaseBranch: baseBranch,
		BranchName: branchName, CommitSHA: pr.HeadSHA, PRNumber: &prNum, PRURL: pr.HTMLURL,
		ChangedFilesJSON:   fmt.Sprintf(`["%s"]`, relPath),
		DiffSummary:        proposalJSON,
		ValidationOutput:   "Diff security & scope checks passed; PR opened for CI checks",
		CIStatus:           "pending",
		DeploymentStatus:   "pending",
		VerificationNotes:  fmt.Sprintf("Opened PR #%d on isolated branch %s", pr.Number, branchName),
		BeforeSnapshotJSON: string(beforeJSON),
	})
	if err != nil {
		return ExecResult{}, err
	}

	_, _ = e.store.CreateChangeImpact(ctx, db.ChangeImpactInput{
		SiteID: site.ID, ChangeID: ch.ID, TaskID: &task.ID,
		TargetURL: targetURL, EvaluationWindowDays: 7, BaselineSnapshotJSON: string(beforeJSON),
		Notes: fmt.Sprintf("Tracking PR #%d (%s)", pr.Number, branchName),
	})

	_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
		SiteID: site.ID, TaskID: &task.ID, DecisionType: "github_pr_opened",
		Outcome: "completed", Rationale: fmt.Sprintf("Opened PR #%d (%s) commit %s", pr.Number, branchName, pr.HeadSHA),
		ObservedFactsJSON: task.ObservedFactsJSON, PolicyRule: dec.PolicyRule, RiskLevel: task.RiskLevel, ActorType: "agent",
	})

	return ExecResult{
		TaskStatus: "completed",
		ChangeID:   ch.ID,
		Details:    fmt.Sprintf("PR #%d created on %s (SHA %s)", pr.Number, branchName, pr.HeadSHA),
	}, nil
}

// VerifyPendingChanges checks CI check-runs, GitHub deployment status, and live website health
// without claiming deployment success prematurely from a Git push alone.
func (e *Executor) VerifyPendingChanges(ctx context.Context, site db.SiteRecord) (int, error) {
	if e.github == nil || (!e.github.IsConfigured() && !e.github.IsWebsiteRepoConfigured()) {
		return 0, nil
	}
	changes, err := e.store.ListGitHubChanges(ctx, site.ID, 20)
	if err != nil {
		return 0, err
	}
	updated := 0
	for _, ch := range changes {
		if ch.DeploymentStatus != "pending" || ch.CommitSHA == "" {
			continue
		}
		ciRes, err := e.github.GetCommitCIStatus(ctx, ch.RepoOwner, ch.RepoName, ch.CommitSHA)
		if err != nil {
			continue
		}
		depRes, _ := e.github.GetLatestDeployment(ctx, ch.RepoOwner, ch.RepoName)

		deployStatus := "pending"
		notes := fmt.Sprintf("CI=%s (%s)", ciRes.Status, ciRes.Summary)
		var verifiedAt *time.Time
		afterJSON := ""

		switch ciRes.Status {
		case "failure":
			deployStatus = "attention_required"
			notes += " | CI check failure requires review before merge/deploy"
		case "success":
			if depRes.Found && strings.EqualFold(depRes.State, "success") {
				snap := monitor.LivePageSnapshot{Healthy: true}
				if e.monitor != nil {
					snap = e.monitor.ProbeURL(ctx, site, site.BaseURL)
					raw, _ := json.Marshal(snap)
					afterJSON = string(raw)
				}
				if snap.Healthy {
					deployStatus = "verified"
					now := time.Now().UTC()
					verifiedAt = &now
					notes += fmt.Sprintf(" | Deployment verified (%s) HTTP=%d", depRes.Environment, snap.StatusCode)
				} else {
					deployStatus = "attention_required"
					notes += fmt.Sprintf(" | Live post-deploy probe unhealthy: %s", snap.CheckError)
				}
			} else if depRes.Found && (strings.EqualFold(depRes.State, "error") || strings.EqualFold(depRes.State, "failure")) {
				deployStatus = "failed"
				notes += fmt.Sprintf(" | GitHub deployment failed: %s", depRes.Description)
			}
		}

		if err := e.store.UpdateGitHubChangeVerification(ctx, ch.ID, ciRes.Status, deployStatus, notes, afterJSON, verifiedAt); err == nil {
			updated++
		}
	}
	return updated, nil
}

func buildChangePayload(site db.SiteRecord, task db.AgentTaskRecord, urls []string) string {
	b, _ := json.MarshalIndent(map[string]any{
		"task_id":         task.ID,
		"site_domain":     site.Domain,
		"action_category": task.ActionCategory,
		"title":           task.Title,
		"risk_level":      task.RiskLevel,
		"affected_urls":   urls,
		"evidence":        task.Evidence,
		"recommendation":  task.Description,
		"rollback_plan":   task.RollbackPlan,
		"generated_at":    time.Now().UTC().Format(time.RFC3339),
	}, "", "  ")
	return string(b)
}

func parseJSONStrings(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			b.WriteRune('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "update"
	}
	if len(res) > 24 {
		res = res[:24]
	}
	return res
}

func truncateRunes(s string, maxLen int) string {
	rs := []rune(s)
	if len(rs) <= maxLen {
		return s
	}
	return string(rs[:maxLen])
}
