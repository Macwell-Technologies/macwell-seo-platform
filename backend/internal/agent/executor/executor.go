package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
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
	llm     *llm.Client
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

// SetLLMClient attaches the multi-provider author & independent peer-reviewer LLM client.
func (e *Executor) SetLLMClient(client *llm.Client) {
	e.llm = client
}

// ExecuteTask runs a single claimed task strictly within centralized safety boundaries.
func (e *Executor) ExecuteTask(ctx context.Context, site db.SiteRecord, acfg db.AgentConfigRecord, task db.AgentTaskRecord) (ExecResult, error) {
	affectedURLs := parseJSONStrings(task.AffectedURLsJSON)
	dailyCount, _ := e.store.CountRecentGitHubChanges(ctx, site.ID, time.Now().UTC().Add(-24*time.Hour))
	dec := policy.Evaluate(e.cfg.AutoPublishEnabled, acfg, task.ActionCategory, len(affectedURLs), dailyCount)

	var consumedApproval *db.AgentApprovalRecord
	if task.Status == "approved" || task.PreClaimStatus == "approved" {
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
	authorModel := "deterministic-planner"
	reviewDiff := proposalJSON

	// Route website-facing SEO tasks to the separate authorized website repository when configured.
	if e.website != nil && e.website.TargetsWebsiteRepo(task.ActionCategory) &&
		strings.EqualFold(owner, e.cfg.GitHubOwner) && strings.EqualFold(repo, e.cfg.GitHubRepo) {
		webOwner, webRepo, webBranch, _ := e.website.TargetSpec()
		owner, repo, baseBranch = webOwner, webRepo, webBranch
		changes, authorModel, reviewDiff = e.website.PrepareLiveSEOChanges(ctx, task, site, affectedURLs, proposalJSON, e.llm)
		relPath = changes[0].Path
		repoConfigured = e.github != nil && e.github.IsWebsiteRepoConfigured()
	}

	changedPaths := make([]string, 0, len(changes))
	for _, chItem := range changes {
		changedPaths = append(changedPaths, chItem.Path)
	}
	changedPathsJSONBytes, _ := json.Marshal(changedPaths)
	changedPathsJSON := string(changedPathsJSONBytes)

	// Run independent cross-model + deterministic peer review before creating any PR.
	reviewRes := llm.PeerReviewResult{
		Approved:      true,
		Verdict:       "approved",
		ReviewerModel: "deterministic-validator",
		Mode:          "deterministic_guard",
		Notes:         "Deterministic diff & safety policy checks passed.",
	}
	if e.llm != nil && (acfg.RequirePeerReview || acfg.AutoMergeLowRiskPR) {
		reviewRes = e.llm.PeerReviewChange(ctx, &site.ID, authorModel, task.ActionCategory, strings.Join(affectedURLs, ", "), reviewDiff, task.Evidence)
	} else {
		// Still enforce deterministic injection & empty checks when llm client isn't wired.
		if policy.DetectPromptInjection(reviewDiff) || strings.TrimSpace(reviewDiff) == "" {
			reviewRes = llm.PeerReviewResult{
				Approved: false, Verdict: "rejected", ReviewerModel: "deterministic-validator",
				Mode: "deterministic_guard", Notes: "Rejected by deterministic security guard.",
			}
		}
	}
	if !reviewRes.Approved {
		_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
			SiteID: site.ID, TaskID: &task.ID, DecisionType: "peer_review",
			Outcome: "rejected", Rationale: reviewRes.Notes,
			ObservedFactsJSON: task.ObservedFactsJSON, PolicyRule: "independent_peer_review_gate",
			RiskLevel: task.RiskLevel, ActorType: "agent",
		})
		return ExecResult{
			TaskStatus: "deferred",
			Details:    fmt.Sprintf("Blocked by independent peer review (%s): %s", reviewRes.ReviewerModel, reviewRes.Notes),
		}, nil
	}

	// If GitHub write credentials are missing, record honest setup_required state rather than pretending.
	if e.github == nil || !repoConfigured {
		ch, err := e.store.CreateGitHubChange(ctx, db.GitHubChangeInput{
			SiteID: site.ID, TaskID: &task.ID, ApprovalID: approvalID,
			RepoOwner: owner, RepoName: repo, BaseBranch: baseBranch,
			ChangedFilesJSON:   changedPathsJSON,
			DiffSummary:        reviewDiff,
			ValidationOutput:   "Prepared validated SEO change payload; GitHub execution paused pending repository credentials",
			ReviewerModel:      reviewRes.ReviewerModel,
			ReviewerVerdict:    reviewRes.Verdict,
			ReviewerNotes:      reviewRes.Notes,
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
		"## Automated SEO Improvement Proposal (Task #%d)\n\n- **Category:** %s\n- **Risk Level:** %s\n- **Author:** %s\n- **Peer Review:** %s (%s) — %s\n- **Target URL(s):** %s\n- **Evidence:** %s\n- **Expected Benefit:** %s\n- **Rollback Plan:** %s\n",
		task.ID, task.ActionCategory, task.RiskLevel, authorModel, reviewRes.Verdict, reviewRes.ReviewerModel, reviewRes.Notes,
		strings.Join(affectedURLs, ", "), truncateRunes(task.Evidence, 300), task.ExpectedBenefit, task.RollbackPlan,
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
		ChangedFilesJSON:   changedPathsJSON,
		DiffSummary:        reviewDiff,
		ValidationOutput:   "Diff security, scope checks & peer review passed; PR opened for CI checks",
		ReviewerModel:      reviewRes.ReviewerModel,
		ReviewerVerdict:    reviewRes.Verdict,
		ReviewerNotes:      reviewRes.Notes,
		CIStatus:           "pending",
		DeploymentStatus:   "pending",
		VerificationNotes:  fmt.Sprintf("Opened PR #%d on isolated branch %s (%s)", pr.Number, branchName, relPath),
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

// IsLiveOverrideCategory reports whether the task updates the shared live Next.js override file.
func (e *Executor) IsLiveOverrideCategory(actionCategory string) bool {
	return e != nil && e.website != nil && e.website.EditsLiveOverrideFile(actionCategory)
}

// HasActiveOverrideChange reports whether any open or actively deploying PR already modifies the shared
// live Next.js override file (src/data/seo-overrides.json) so concurrent edits serialize cleanly.
func (e *Executor) HasActiveOverrideChange(ctx context.Context, siteID uint64) (bool, string) {
	if e == nil || e.store == nil {
		return false, ""
	}
	changes, err := e.store.ListGitHubChanges(ctx, siteID, 50)
	if err != nil {
		return false, ""
	}
	for _, ch := range changes {
		if ch.DeploymentStatus != "pending" && ch.DeploymentStatus != "merged_deploying" {
			continue
		}
		if strings.Contains(ch.ChangedFilesJSON, website.OverridesFilePath) {
			return true, formatChangeLabel(ch)
		}
	}
	return false, ""
}

// VerifyPendingChanges checks CI check-runs, merges at most one verified low-risk PR at a time per
// repository (keeping other ready PRs queued until the active merge+deploy completes), and verifies live HTTP health.
func (e *Executor) VerifyPendingChanges(ctx context.Context, site db.SiteRecord) (int, error) {
	if e.github == nil || (!e.github.IsConfigured() && !e.github.IsWebsiteRepoConfigured()) {
		return 0, nil
	}
	acfg, _ := e.store.GetOrCreateAgentConfig(ctx, site.ID, db.AgentConfigInput{Enabled: true, RequirePRForChanges: true})
	changes, err := e.store.ListGitHubChanges(ctx, site.ID, 50)
	if err != nil {
		return 0, err
	}

	updated := 0
	activeDeployLabel := map[string]string{}

	repoKey := func(ch db.GitHubChangeRecord) string {
		return strings.ToLower(strings.TrimSpace(ch.RepoOwner) + "/" + strings.TrimSpace(ch.RepoName))
	}

	verifyOne := func(ch db.GitHubChangeRecord) string {
		checkSHA := ch.CommitSHA
		if ch.DeploymentStatus == "pending" && ch.PRNumber != nil && *ch.PRNumber > 0 {
			if prState, pErr := e.github.GetPullRequestState(ctx, ch.RepoOwner, ch.RepoName, *ch.PRNumber); pErr == nil {
				if prState.Merged && prState.MergeCommitSHA != "" {
					_ = e.store.UpdateGitHubChangeMerged(ctx, ch.ID, prState.MergeCommitSHA, "merged_deploying",
						fmt.Sprintf("PR #%d merged (%s); verifying production deployment", *ch.PRNumber, prState.MergeCommitSHA))
					ch.DeploymentStatus = "merged_deploying"
					ch.MergedCommitSHA = prState.MergeCommitSHA
					checkSHA = prState.MergeCommitSHA
				} else if strings.EqualFold(prState.State, "closed") && !prState.Merged {
					if uErr := e.store.UpdateGitHubChangeVerification(ctx, ch.ID, ch.CIStatus, "attention_required",
						fmt.Sprintf("PR #%d was closed on GitHub without merging.", *ch.PRNumber), "", nil); uErr == nil {
						updated++
					}
					return "attention_required"
				}
			}
		}
		if (ch.DeploymentStatus == "merged_deploying" || ch.DeploymentStatus == "attention_required") && ch.MergedCommitSHA != "" {
			checkSHA = ch.MergedCommitSHA
		}
		ciRes, err := e.github.GetCommitCIStatus(ctx, ch.RepoOwner, ch.RepoName, checkSHA)
		if err != nil {
			_ = e.store.UpdateGitHubChangeVerification(ctx, ch.ID, ch.CIStatus, ch.DeploymentStatus,
				"Unable to query GitHub CI/Actions status (ensure Actions: Read-only is enabled on token): "+err.Error(), "", nil)
			return ch.DeploymentStatus
		}
		depRes, _ := e.github.GetLatestDeployment(ctx, ch.RepoOwner, ch.RepoName)

		deployStatus := ch.DeploymentStatus
		notes := fmt.Sprintf("CI=%s (%s)", ciRes.Status, ciRes.Summary)
		var verifiedAt *time.Time
		afterJSON := ""
		rk := repoKey(ch)

		switch ciRes.Status {
		case "failure":
			deployStatus = "attention_required"
			notes += " | CI check failure requires review before merge/deploy"
		case "cancelled":
			// When rapid back-to-back PR merges cancel an intermediate main workflow run due to
			// workflow concurrency (cancel-in-progress), verify whether the latest HEAD on baseBranch succeeded.
			handledSuperseded := false
			if ch.MergedCommitSHA != "" {
				repoSt := e.github.InspectRepo(ctx, ch.RepoOwner, ch.RepoName, ch.BaseBranch)
				if repoSt.HeadSHA != "" && !strings.EqualFold(repoSt.HeadSHA, ch.MergedCommitSHA) {
					if headCI, headErr := e.github.GetCommitCIStatus(ctx, ch.RepoOwner, ch.RepoName, repoSt.HeadSHA); headErr == nil {
						handledSuperseded = true
						switch headCI.Status {
						case "success":
							snap := monitor.LivePageSnapshot{Healthy: true}
							if e.monitor != nil {
								snap = e.monitor.ProbeURL(ctx, site, site.BaseURL)
								raw, _ := json.Marshal(snap)
								afterJSON = string(raw)
							}
							ciRes.Status = "success"
							shortHead := truncateRunes(repoSt.HeadSHA, 7)
							if snap.Healthy {
								deployStatus = "verified"
								now := time.Now().UTC()
								verifiedAt = &now
								notes = fmt.Sprintf("CI=success (Superseded by passing %s CI %s) | Deployment verified (production) HTTP=%d", ch.BaseBranch, shortHead, snap.StatusCode)
							} else {
								deployStatus = "attention_required"
								notes = fmt.Sprintf("CI=success (Superseded by %s %s) | Live post-deploy probe unhealthy: %s", ch.BaseBranch, shortHead, snap.CheckError)
							}
						case "pending", "running":
							ciRes.Status = "running"
							deployStatus = "merged_deploying"
							notes = fmt.Sprintf("Workflow run superseded on merge; waiting for newer %s CI (%s)", ch.BaseBranch, truncateRunes(repoSt.HeadSHA, 7))
						default:
							deployStatus = "attention_required"
							notes += fmt.Sprintf(" | Superseded workflow run; latest %s CI=%s", ch.BaseBranch, headCI.Status)
						}
					}
				}
			}
			if !handledSuperseded {
				deployStatus = "attention_required"
				notes += " | Workflow run cancelled before completion"
			}
		case "success":
			if ch.DeploymentStatus == "pending" && ch.PRNumber != nil && *ch.PRNumber > 0 &&
				e.cfg.AutoPublishEnabled && acfg.AutoExecuteLowRisk && acfg.AutoMergeLowRiskPR {
				isLowRisk := true
				if ch.TaskID != nil {
					if taskRec, tErr := e.store.GetAgentTaskByID(ctx, *ch.TaskID); tErr == nil {
						isLowRisk = taskRec.RiskLevel == policy.RiskLow
					}
				}
				peerOK := !acfg.RequirePeerReview || ch.ReviewerVerdict == "approved" || ch.ReviewerVerdict == ""
				if isLowRisk && peerOK {
					if blocker, busy := activeDeployLabel[rk]; busy {
						notes += fmt.Sprintf(" | Queued for sequential merge behind active deployment (%s)", blocker)
					} else {
						mergeSHA, mErr := e.github.MergePullRequest(ctx, ch.RepoOwner, ch.RepoName, *ch.PRNumber,
							fmt.Sprintf("seo(agent): auto-merge PR #%d after CI & peer review", *ch.PRNumber))
						if mErr == nil {
							_ = e.store.UpdateGitHubChangeMerged(ctx, ch.ID, mergeSHA, "merged_deploying",
								fmt.Sprintf("Auto-merged PR #%d (%s); awaiting production deploy verification", *ch.PRNumber, mergeSHA))
							_ = e.store.InsertAgentDecision(ctx, db.AgentDecisionInput{
								SiteID: site.ID, TaskID: ch.TaskID, DecisionType: "github_pr_auto_merged",
								Outcome: "completed", Rationale: fmt.Sprintf("Auto-merged PR #%d cleanly into %s (%s) after passing CI", *ch.PRNumber, ch.BaseBranch, mergeSHA),
								PolicyRule: "ci_and_peer_review_passed", RiskLevel: policy.RiskLow, ActorType: "agent",
							})
							updated++
							return "merged_deploying"
						}
						notes += " | Auto-merge deferred: " + mErr.Error()
					}
				}
			}

			readyToVerifyLive := (depRes.Found && strings.EqualFold(depRes.State, "success")) ||
				(ch.DeploymentStatus == "merged_deploying" && ciRes.Status == "success" && (!depRes.Found || strings.EqualFold(depRes.State, "success")))
			if readyToVerifyLive {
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
					envLabel := depRes.Environment
					if envLabel == "" {
						envLabel = "production"
					}
					notes += fmt.Sprintf(" | Deployment verified (%s) HTTP=%d", envLabel, snap.StatusCode)
				} else {
					deployStatus = "attention_required"
					notes += fmt.Sprintf(" | Live post-deploy probe unhealthy: %s", snap.CheckError)
				}
			} else if depRes.Found && (strings.EqualFold(depRes.State, "error") || strings.EqualFold(depRes.State, "failure")) {
				deployStatus = "failed"
				notes += fmt.Sprintf(" | GitHub deployment failed: %s", depRes.Description)
			}
		}

		if ciRes.Status != ch.CIStatus || deployStatus != ch.DeploymentStatus || notes != ch.VerificationNotes || afterJSON != "" {
			if err := e.store.UpdateGitHubChangeVerification(ctx, ch.ID, ciRes.Status, deployStatus, notes, afterJSON, verifiedAt); err == nil {
				updated++
			}
		}
		return deployStatus
	}

	// Pass 1 (FIFO oldest-first): verify active merged_deploying changes and recover superseded attention_required
	// records first so we know accurately whether the deployment lane is free or still occupied.
	for i := len(changes) - 1; i >= 0; i-- {
		ch := changes[i]
		isActive := ch.DeploymentStatus == "merged_deploying" ||
			(ch.DeploymentStatus == "attention_required" && ch.MergedCommitSHA != "" && ch.CIStatus == "failure")
		if !isActive || ch.CommitSHA == "" {
			continue
		}
		finalStatus := verifyOne(ch)
		if finalStatus == "merged_deploying" {
			rk := repoKey(ch)
			if _, exists := activeDeployLabel[rk]; !exists {
				activeDeployLabel[rk] = formatChangeLabel(ch)
			}
		}
	}

	// Pass 2 (FIFO oldest-first): process pending PRs, merging strictly ONE PR at a time per repository
	// and leaving any remaining passing PRs queued until the active merge finishes deploying.
	for i := len(changes) - 1; i >= 0; i-- {
		ch := changes[i]
		if ch.DeploymentStatus != "pending" || ch.CommitSHA == "" {
			continue
		}
		finalStatus := verifyOne(ch)
		if finalStatus == "merged_deploying" {
			rk := repoKey(ch)
			if _, exists := activeDeployLabel[rk]; !exists {
				activeDeployLabel[rk] = formatChangeLabel(ch)
			}
		}
	}

	return updated, nil
}

func formatChangeLabel(ch db.GitHubChangeRecord) string {
	if ch.PRNumber != nil && *ch.PRNumber > 0 {
		return fmt.Sprintf("PR #%d", *ch.PRNumber)
	}
	return fmt.Sprintf("change #%d", ch.ID)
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
