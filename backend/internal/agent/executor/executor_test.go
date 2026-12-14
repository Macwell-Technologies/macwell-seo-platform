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

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/github"
)

type fakeExecStore struct {
	db.Store
	approvals []db.AgentApprovalRecord
	consumed  map[uint64]bool
	changes   []db.GitHubChangeRecord
	decisions []db.AgentDecisionInput
	impacts   []db.ChangeImpactRecord
	seq       uint64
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
		BranchName: in.BranchName, CommitSHA: in.CommitSHA, PRNumber: in.PRNumber, PRURL: in.PRURL,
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
