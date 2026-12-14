package executor

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/github"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/website"
)

type fakeExecStore struct {
	db.Store
	acfg      db.AgentConfigRecord
	tasks     map[uint64]db.AgentTaskRecord
	approvals []db.AgentApprovalRecord
	consumed  map[uint64]bool
	changes   []db.GitHubChangeRecord
	decisions []db.AgentDecisionInput
	impacts   []db.ChangeImpactRecord
	seq       uint64
}

func (f *fakeExecStore) GetOrCreateAgentConfig(ctx context.Context, siteID uint64, def db.AgentConfigInput) (db.AgentConfigRecord, error) {
	if f.acfg.SiteID == 0 {
		f.acfg = db.AgentConfigRecord{SiteID: siteID, Enabled: true, RequirePeerReview: true}
	}
	return f.acfg, nil
}

func (f *fakeExecStore) GetAgentTaskByID(ctx context.Context, taskID uint64) (db.AgentTaskRecord, error) {
	if t, ok := f.tasks[taskID]; ok {
		return t, nil
	}
	return db.AgentTaskRecord{}, db.ErrNotFound
}

func (f *fakeExecStore) CountRecentGitHubChanges(ctx context.Context, siteID uint64, since time.Time) (int64, error) {
	return 0, nil
}

func (f *fakeExecStore) ListAgentApprovals(ctx context.Context, siteID uint64, status string, limit int) ([]db.AgentApprovalRecord, error) {
	var out []db.AgentApprovalRecord
	for _, a := range f.approvals {
		if a.SiteID == siteID && (status == "" || a.Status == status) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *fakeExecStore) CreateAgentApproval(ctx context.Context, in db.AgentApprovalInput) (db.AgentApprovalRecord, error) {
	f.seq++
	rec := db.AgentApprovalRecord{ID: f.seq, SiteID: in.SiteID, TaskID: in.TaskID, ApprovalNonce: in.ApprovalNonce, Status: "pending"}
	f.approvals = append(f.approvals, rec)
	return rec, nil
}

func (f *fakeExecStore) ConsumeApprovedNonce(ctx context.Context, approvalID uint64, nonce string) (bool, error) {
	if f.consumed == nil {
		f.consumed = map[uint64]bool{}
	}
	if f.consumed[approvalID] {
		return false, nil
	}
	for i := range f.approvals {
		if f.approvals[i].ID == approvalID && f.approvals[i].ApprovalNonce == nonce && f.approvals[i].Status == "approved" {
			f.approvals[i].Status = "consumed"
			f.consumed[approvalID] = true
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeExecStore) InsertAgentDecision(ctx context.Context, in db.AgentDecisionInput) error {
	f.decisions = append(f.decisions, in)
	return nil
}

func (f *fakeExecStore) CreateGitHubChange(ctx context.Context, in db.GitHubChangeInput) (db.GitHubChangeRecord, error) {
	f.seq++
	rec := db.GitHubChangeRecord{
		ID: f.seq, SiteID: in.SiteID, TaskID: in.TaskID, RepoOwner: in.RepoOwner, RepoName: in.RepoName,
		BaseBranch: in.BaseBranch, BranchName: in.BranchName, CommitSHA: in.CommitSHA, PRNumber: in.PRNumber, PRURL: in.PRURL,
		ReviewerModel: in.ReviewerModel, ReviewerVerdict: in.ReviewerVerdict, ReviewerNotes: in.ReviewerNotes,
		CIStatus: in.CIStatus, DeploymentStatus: in.DeploymentStatus,
	}
	f.changes = append(f.changes, rec)
	return rec, nil
}

func (f *fakeExecStore) ListGitHubChanges(ctx context.Context, siteID uint64, limit int) ([]db.GitHubChangeRecord, error) {
	return f.changes, nil
}

func (f *fakeExecStore) UpdateGitHubChangeVerification(ctx context.Context, id uint64, ciStatus, deployStatus, notes, after string, verifiedAt *time.Time) error {
	for i := range f.changes {
		if f.changes[i].ID == id {
			f.changes[i].CIStatus = ciStatus
			f.changes[i].DeploymentStatus = deployStatus
			f.changes[i].VerificationNotes = notes
			if after != "" {
				f.changes[i].AfterSnapshotJSON = after
			}
			f.changes[i].VerifiedAt = verifiedAt
		}
	}
	return nil
}

func (f *fakeExecStore) UpdateGitHubChangeMerged(ctx context.Context, id uint64, mergedSHA, deployStatus, notes string) error {
	for i := range f.changes {
		if f.changes[i].ID == id {
			f.changes[i].MergedCommitSHA = mergedSHA
			f.changes[i].DeploymentStatus = deployStatus
			f.changes[i].VerificationNotes = notes
		}
	}
	return nil
}

func (f *fakeExecStore) CreateChangeImpact(ctx context.Context, in db.ChangeImpactInput) (db.ChangeImpactRecord, error) {
	f.seq++
	rec := db.ChangeImpactRecord{ID: f.seq, SiteID: in.SiteID, ChangeID: in.ChangeID, Outcome: "pending_observation"}
	f.impacts = append(f.impacts, rec)
	return rec, nil
}

func (f *fakeExecStore) RecordLLMUsage(ctx context.Context, in db.LLMUsageInput) error {
	return nil
}

func (f *fakeExecStore) GetDailyLLMUsageSummary(ctx context.Context, usageDate time.Time) (db.LLMUsageSummary, error) {
	return db.LLMUsageSummary{UsageDate: usageDate.UTC().Format("2006-01-02")}, nil
}

func TestExecutorPolicyApprovalsReplayProtectionAndGitHubPR(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/git/ref/heads/main"):
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "base999"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/seo-agent/task-1"})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/contents/"):
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/contents/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "commit777"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pulls"):
			_ = json.NewEncoder(w).Encode(map[string]any{"number": 9, "html_url": "https://github.com/Macwell-Technologies/macwell-seo-platform/pull/9", "state": "open"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	store := &fakeExecStore{}
	cfg := config.Config{
		AutoPublishEnabled: false,
		GitHubToken:        "tok-secret",
		GitHubOwner:        "Macwell-Technologies",
		GitHubRepo:         "macwell-seo-platform",
		GitHubBaseBranch:   "main",
		GitHubAPIBaseURL:   srv.URL,
	}
	gh := github.NewClient(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ex := New(cfg, store, gh, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	site := db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}
	acfg := db.AgentConfigRecord{SiteID: 1, Enabled: true, AuthorizedRepoOwner: "Macwell-Technologies", AuthorizedRepoName: "macwell-seo-platform", BaseBranch: "main"}
	task := db.AgentTaskRecord{ID: 1, SiteID: 1, ActionCategory: "meta_title", Title: "Clarify home title", RiskLevel: "low", Status: "queued", Evidence: "empty title"}

	// 1. Without approval/auto-publish, execution creates pending approval.
	res1, err := ex.ExecuteTask(context.Background(), site, acfg, task)
	if err != nil || res1.TaskStatus != "awaiting_approval" || len(store.approvals) != 1 {
		t.Fatalf("expected awaiting_approval, got %+v err=%v", res1, err)
	}

	// 2. Grant approval and execute once -> must succeed and open PR #9.
	store.approvals[0].Status = "approved"
	task.Status = "approved"
	res2, err := ex.ExecuteTask(context.Background(), site, acfg, task)
	if err != nil || res2.TaskStatus != "completed" || len(store.changes) != 1 || *store.changes[0].PRNumber != 9 {
		t.Fatalf("expected PR opened cleanly on approved execution, got %+v err=%v", res2, err)
	}

	// 3. Replaying the exact same approved task MUST fail closed.
	res3, err := ex.ExecuteTask(context.Background(), site, acfg, task)
	if err == nil || res3.TaskStatus != "failed" {
		t.Fatalf("expected approval replay to fail closed, got %+v err=%v", res3, err)
	}
}

func TestAutonomousPeerReviewedWebsitePRAndCIMerge(t *testing.T) {
	prMerged := false
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/git/ref/heads/main"):
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "webbase1"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/seo-agent/task-42"})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/contents/"):
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/contents/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "prhead42"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pulls"):
			_ = json.NewEncoder(w).Encode(map[string]any{"number": 19, "html_url": "https://github.com/savangajera7/macwell/pull/19", "state": "open"})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/pulls/19":
			_ = json.NewEncoder(w).Encode(map[string]any{"state": "open", "head": map[string]string{"sha": "prhead42"}})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/check-runs"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"check_runs":  []map[string]string{{"name": "pnpm-build", "status": "completed", "conclusion": "success"}},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/repos/savangajera7/macwell/pulls/19/merge":
			prMerged = true
			_ = json.NewEncoder(w).Encode(map[string]any{"merged": true, "sha": "mainmerge42"})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/deployments"):
			_ = json.NewEncoder(w).Encode([]any{})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	reviewerVerdict := `{"verdict":"rejected","reason":"Too generic"}`
	aiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&reqBody)
		if reqBody.Model == "author-model" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]string{"content": `{"title":"CRM Development | Macwell Technologies","description":"Custom CRM development and workflow automation engineered by Macwell Technologies for sales and operations teams."}`}}},
				"usage":   map[string]any{"prompt_tokens": 20, "completion_tokens": 10, "total_tokens": 30},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": reviewerVerdict}}},
			"usage":   map[string]any{"prompt_tokens": 20, "completion_tokens": 10, "total_tokens": 30},
		})
	}))
	defer aiSrv.Close()

	cfg := config.Config{
		AutoPublishEnabled:      true,
		GitHubToken:             "org-tok",
		GitHubOwner:             "Macwell-Technologies",
		GitHubRepo:              "macwell-seo-platform",
		GitHubBaseBranch:        "main",
		GitHubAPIBaseURL:        ghSrv.URL,
		WebsiteRepoOwner:        "savangajera7",
		WebsiteRepoName:         "macwell",
		WebsiteRepoBranch:       "main",
		WebsiteRepoToken:        "web-tok",
		WebsiteRepoFramework:    "nextjs-ts-pnpm",
		WebsitePROnly:           true,
		LiteLLMBaseURL:          aiSrv.URL,
		LiteLLMAPIKey:           "a-key",
		LiteLLMModel:            "author-model",
		AIReviewerBaseURL:       aiSrv.URL,
		AIReviewerAPIKey:        "r-key",
		AIReviewerModel:         "reviewer-model",
		LiteLLMTimeout:          5 * time.Second,
		LiteLLMDailyTokenBudget: 10000,
		LiteLLMDailyCostBudget:  5.0,
	}

	acfg := db.AgentConfigRecord{
		SiteID:                1,
		Enabled:               true,
		AutoExecuteLowRisk:    true,
		RequirePRForChanges:   true,
		AutoMergeLowRiskPR:    true,
		RequirePeerReview:     true,
		AuthorizedRepoOwner:   "Macwell-Technologies",
		AuthorizedRepoName:    "macwell-seo-platform",
		BaseBranch:            "main",
		MaxDailyGitHubChanges: 5,
		AllowedAutoCategories: `["meta_description","meta_title"]`,
	}
	task := db.AgentTaskRecord{
		ID: 42, SiteID: 1, ActionCategory: "meta_description",
		Title: "Improve CRM meta description", RiskLevel: "low", Status: "queued",
		AffectedURLsJSON: `["https://macwelltechnologies.com/services/crm-development"]`,
		Evidence:         "Meta description is shorter than 90 characters.",
	}
	store := &fakeExecStore{
		acfg:  acfg,
		tasks: map[uint64]db.AgentTaskRecord{42: task},
	}

	gh := github.NewClient(cfg, nil)
	web := website.NewAdapter(cfg, gh)
	llmClient := llm.NewClient(cfg, store, nil)
	ex := New(cfg, store, gh, nil, nil)
	ex.SetWebsiteAdapter(web)
	ex.SetLLMClient(llmClient)

	site := db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}

	// 1. Peer reviewer blocks unsafe/rejected draft before opening PR.
	resBlocked, err := ex.ExecuteTask(context.Background(), site, acfg, task)
	if err != nil || resBlocked.TaskStatus != "deferred" || len(store.changes) != 0 {
		t.Fatalf("expected peer review rejection to block PR, got %+v err=%v", resBlocked, err)
	}

	// 2. Peer reviewer approves -> opens PR #19 on savangajera7/macwell with reviewer metadata.
	reviewerVerdict = `{"verdict":"approved","reason":"Concise and accurate"}`
	resOK, err := ex.ExecuteTask(context.Background(), site, acfg, task)
	if err != nil || resOK.TaskStatus != "completed" || len(store.changes) != 1 || store.changes[0].RepoName != "macwell" || store.changes[0].ReviewerVerdict != "approved" {
		t.Fatalf("expected approved website PR, got %+v changes=%+v err=%v", resOK, store.changes, err)
	}

	// 3. VerifyPendingChanges auto-merges PR #19 after passing CI, then verifies deployment on next tick.
	n1, err := ex.VerifyPendingChanges(context.Background(), site)
	if err != nil || n1 != 1 || !prMerged || store.changes[0].DeploymentStatus != "merged_deploying" {
		t.Fatalf("expected PR auto-merge after passing CI, n=%d merged=%t ch=%+v err=%v", n1, prMerged, store.changes[0], err)
	}
	n2, err := ex.VerifyPendingChanges(context.Background(), site)
	if err != nil || n2 != 1 || store.changes[0].DeploymentStatus != "verified" {
		t.Fatalf("expected live deployment verification after merge CI, n=%d ch=%+v err=%v", n2, store.changes[0], err)
	}
}

func TestVerifyPendingChangesRecoversSupersededCancelledMainRun(t *testing.T) {
	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell":
			_ = json.NewEncoder(w).Encode(map[string]any{"private": false})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "head_latest_ok"}})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/check-runs"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible by personal access token"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/actions/runs":
			headSHA := r.URL.Query().Get("head_sha")
			if headSHA == "superseded_sha" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"total_count": 1,
					"workflow_runs": []map[string]string{
						{"name": "Verify, Build & Deploy", "status": "completed", "conclusion": "cancelled"},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"workflow_runs": []map[string]string{
					{"name": "Verify, Build & Deploy", "status": "completed", "conclusion": "success"},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	cfg := config.Config{
		WebsiteRepoOwner:  "savangajera7",
		WebsiteRepoName:   "macwell",
		WebsiteRepoBranch: "main",
		WebsiteRepoToken:  "fine-grained-pat",
		GitHubAPIBaseURL:  ghSrv.URL,
	}
	store := &fakeExecStore{
		changes: []db.GitHubChangeRecord{
			{
				ID:               10,
				SiteID:           1,
				RepoOwner:        "savangajera7",
				RepoName:         "macwell",
				BaseBranch:       "main",
				CommitSHA:        "branch_sha",
				MergedCommitSHA:  "superseded_sha",
				CIStatus:         "failure",
				DeploymentStatus: "attention_required",
			},
		},
	}
	gh := github.NewClient(cfg, nil)
	ex := New(cfg, store, gh, nil, nil)
	site := db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}

	updated, err := ex.VerifyPendingChanges(context.Background(), site)
	if err != nil || updated != 1 {
		t.Fatalf("expected VerifyPendingChanges to recover 1 superseded record, got updated=%d err=%v", updated, err)
	}
	if store.changes[0].CIStatus != "success" || store.changes[0].DeploymentStatus != "verified" {
		t.Fatalf("expected CI=success and deploy=verified, got %+v", store.changes[0])
	}
}

func TestVerifyPendingChangesMergesOnePRAtATimeFIFO(t *testing.T) {
	var mergedPRs []string
	pr1DeployCI := "pending"

	ghSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/pulls/1":
			_ = json.NewEncoder(w).Encode(map[string]any{"state": "open", "head": map[string]string{"sha": "branch1"}})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/pulls/2":
			_ = json.NewEncoder(w).Encode(map[string]any{"state": "open", "head": map[string]string{"sha": "branch2"}})
		case r.Method == http.MethodPut && r.URL.Path == "/repos/savangajera7/macwell/pulls/1/merge":
			mergedPRs = append(mergedPRs, "1")
			_ = json.NewEncoder(w).Encode(map[string]any{"merged": true, "sha": "merged1"})
		case r.Method == http.MethodPut && r.URL.Path == "/repos/savangajera7/macwell/pulls/2/merge":
			mergedPRs = append(mergedPRs, "2")
			_ = json.NewEncoder(w).Encode(map[string]any{"merged": true, "sha": "merged2"})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/check-runs"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible by personal access token"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/actions/runs":
			sha := r.URL.Query().Get("head_sha")
			if sha == "merged1" {
				if pr1DeployCI == "pending" {
					_ = json.NewEncoder(w).Encode(map[string]any{
						"total_count": 1,
						"workflow_runs": []map[string]string{
							{"name": "Deploy", "status": "in_progress", "conclusion": ""},
						},
					})
					return
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"workflow_runs": []map[string]string{
					{"name": "Deploy", "status": "completed", "conclusion": "success"},
				},
			})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/deployments"):
			_ = json.NewEncoder(w).Encode([]any{})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ghSrv.Close()

	cfg := config.Config{
		AutoPublishEnabled: true,
		WebsiteRepoOwner:   "savangajera7",
		WebsiteRepoName:    "macwell",
		WebsiteRepoBranch:  "main",
		WebsiteRepoToken:   "fine-grained-pat",
		GitHubAPIBaseURL:   ghSrv.URL,
	}
	pr1 := uint32(1)
	pr2 := uint32(2)
	store := &fakeExecStore{
		acfg: db.AgentConfigRecord{
			SiteID:             1,
			Enabled:            true,
			AutoExecuteLowRisk: true,
			AutoMergeLowRiskPR: true,
		},
		changes: []db.GitHubChangeRecord{
			// Listed DESC just like MySQL ListGitHubChanges (newest first)
			{ID: 20, SiteID: 1, RepoOwner: "savangajera7", RepoName: "macwell", BaseBranch: "main", CommitSHA: "branch2", PRNumber: &pr2, CIStatus: "pending", DeploymentStatus: "pending"},
			{ID: 10, SiteID: 1, RepoOwner: "savangajera7", RepoName: "macwell", BaseBranch: "main", CommitSHA: "branch1", PRNumber: &pr1, CIStatus: "pending", DeploymentStatus: "pending"},
		},
	}
	gh := github.NewClient(cfg, nil)
	ex := New(cfg, store, gh, nil, nil)
	site := db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}

	// Tick 1: Only oldest PR #1 merges; PR #2 stays queued.
	if _, err := ex.VerifyPendingChanges(context.Background(), site); err != nil {
		t.Fatalf("tick 1 error: %v", err)
	}
	if len(mergedPRs) != 1 || mergedPRs[0] != "1" {
		t.Fatalf("expected only PR #1 merged on tick 1, got mergedPRs=%v", mergedPRs)
	}
	if store.changes[0].DeploymentStatus != "pending" || !strings.Contains(store.changes[0].VerificationNotes, "Queued for sequential merge") {
		t.Fatalf("expected PR #2 queued behind PR #1, got %+v", store.changes[0])
	}

	// Tick 2: PR #1 still deploying -> PR #2 must NOT merge yet.
	if _, err := ex.VerifyPendingChanges(context.Background(), site); err != nil {
		t.Fatalf("tick 2 error: %v", err)
	}
	if len(mergedPRs) != 1 {
		t.Fatalf("expected PR #2 still waiting while PR #1 deploys, got mergedPRs=%v", mergedPRs)
	}

	// Tick 3: PR #1 deployment finishes -> PR #1 becomes verified and PR #2 starts merging!
	pr1DeployCI = "success"
	if _, err := ex.VerifyPendingChanges(context.Background(), site); err != nil {
		t.Fatalf("tick 3 error: %v", err)
	}
	if store.changes[1].DeploymentStatus != "verified" {
		t.Fatalf("expected PR #1 verified on tick 3, got %+v", store.changes[1])
	}
	if len(mergedPRs) != 2 || mergedPRs[1] != "2" || store.changes[0].DeploymentStatus != "merged_deploying" {
		t.Fatalf("expected PR #2 to start merging after PR #1 verified, got mergedPRs=%v ch2=%+v", mergedPRs, store.changes[0])
	}
}
