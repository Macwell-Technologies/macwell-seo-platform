package queue

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/executor"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/github"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/website"
)

type fakeQueueStore struct {
	db.Store
	tasks           []db.AgentTaskRecord
	approvals       []db.AgentApprovalRecord
	changes         []db.GitHubChangeRecord
	attempts        []db.AgentTaskAttemptRecord
	recoverCalled   bool
	claimCalls      atomic.Int32
	finishedStatus  string
	finishedBackoff uint32
	consumedNonces  int
	releasedCalls   int
}

func (f *fakeQueueStore) RecoverExpiredAgentLocks(ctx context.Context, now time.Time) (int64, error) {
	f.recoverCalled = true
	return 1, nil
}

func (f *fakeQueueStore) ClaimDueAgentTasks(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]db.AgentTaskRecord, error) {
	if f.claimCalls.Add(1) > 1 {
		return nil, nil
	}
	for i := range f.tasks {
		f.tasks[i].AttemptCount++
		f.tasks[i].PreClaimStatus = f.tasks[i].Status
		f.tasks[i].Status = "running"
	}
	return f.tasks, nil
}

func (f *fakeQueueStore) RecordTaskAttemptStart(ctx context.Context, taskID uint64, attempt uint8, workerID string) (uint64, error) {
	f.attempts = append(f.attempts, db.AgentTaskAttemptRecord{ID: uint64(len(f.attempts) + 1), TaskID: taskID, AttemptNumber: attempt})
	return uint64(len(f.attempts)), nil
}

func (f *fakeQueueStore) FinishTaskAttemptAndUpdateTask(ctx context.Context, attemptID, taskID uint64, attemptStatus, taskStatus string, backoffSec uint32, nextAttempt *time.Time, errMsg, detailsJSON string) error {
	f.finishedStatus = taskStatus
	f.finishedBackoff = backoffSec
	for i := range f.tasks {
		if f.tasks[i].ID == taskID {
			f.tasks[i].Status = taskStatus
		}
	}
	return nil
}

func (f *fakeQueueStore) CountRecentGitHubChanges(ctx context.Context, siteID uint64, since time.Time) (int64, error) {
	return 0, nil
}

func (f *fakeQueueStore) CreateAgentApproval(ctx context.Context, in db.AgentApprovalInput) (db.AgentApprovalRecord, error) {
	rec := db.AgentApprovalRecord{ID: uint64(len(f.approvals) + 1), SiteID: in.SiteID, TaskID: in.TaskID, ApprovalNonce: in.ApprovalNonce, Status: "pending"}
	f.approvals = append(f.approvals, rec)
	return rec, nil
}

func (f *fakeQueueStore) ListAgentApprovals(ctx context.Context, siteID uint64, status string, limit int) ([]db.AgentApprovalRecord, error) {
	var out []db.AgentApprovalRecord
	for _, a := range f.approvals {
		if a.SiteID == siteID && (status == "" || a.Status == status) {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *fakeQueueStore) ConsumeApprovedNonce(ctx context.Context, approvalID uint64, nonce string) (bool, error) {
	for i := range f.approvals {
		if f.approvals[i].ID == approvalID && f.approvals[i].ApprovalNonce == nonce && f.approvals[i].Status == "approved" {
			f.approvals[i].Status = "consumed"
			f.consumedNonces++
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeQueueStore) CreateGitHubChange(ctx context.Context, in db.GitHubChangeInput) (db.GitHubChangeRecord, error) {
	return db.GitHubChangeRecord{ID: 1, SiteID: in.SiteID, TaskID: in.TaskID}, nil
}

func (f *fakeQueueStore) ListGitHubChanges(ctx context.Context, siteID uint64, limit int) ([]db.GitHubChangeRecord, error) {
	return f.changes, nil
}

func (f *fakeQueueStore) ReleaseTaskBackToQueue(ctx context.Context, taskID uint64, status string, delay time.Duration, reason string) error {
	f.releasedCalls++
	for i := range f.tasks {
		if f.tasks[i].ID == taskID {
			f.tasks[i].Status = status
			if f.tasks[i].AttemptCount > 0 {
				f.tasks[i].AttemptCount--
			}
			f.tasks[i].LastError = reason
		}
	}
	return nil
}

func (f *fakeQueueStore) InsertAgentDecision(ctx context.Context, in db.AgentDecisionInput) error {
	return nil
}

func (f *fakeQueueStore) UpdateAgentTaskStatus(ctx context.Context, taskID uint64, status, lastError string) error {
	f.finishedStatus = status
	return nil
}

func TestQueueRecoveryAndProcessing(t *testing.T) {
	store := &fakeQueueStore{
		tasks: []db.AgentTaskRecord{
			{ID: 10, SiteID: 1, ActionCategory: "meta_title", Title: "Fix title", RiskLevel: "low", Status: "queued", MaxAttempts: 3},
		},
	}
	exec := executor.New(config.Config{AutoPublishEnabled: false}, store, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	q := New(store, exec, "test-worker", slog.New(slog.NewTextHandler(io.Discard, nil)))

	rec, err := q.RecoverExpiredLocks(context.Background())
	if err != nil || rec != 1 || !store.recoverCalled {
		t.Fatalf("expected RecoverExpiredLocks=1, got %d err=%v", rec, err)
	}

	n, err := q.ProcessPending(context.Background(), db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com"}, db.AgentConfigRecord{SiteID: 1, Enabled: true}, 2)
	if err != nil || n != 1 {
		t.Fatalf("expected ProcessPending to process 1 task cleanly, got n=%d err=%v", n, err)
	}
	if store.finishedStatus != "awaiting_approval" {
		t.Fatalf("expected manual kill-switch to move task to awaiting_approval, got %q", store.finishedStatus)
	}
}

func TestQueueClaimedApprovedTaskExecutesInsteadOfRequeueingApproval(t *testing.T) {
	store := &fakeQueueStore{
		tasks: []db.AgentTaskRecord{
			{
				ID:             6,
				SiteID:         1,
				ActionCategory: "meta_title",
				Title:          "Resolve Duplicate <title> shared across 12 pages",
				RiskLevel:      "medium",
				Status:         "approved",
				MaxAttempts:    3,
			},
		},
		approvals: []db.AgentApprovalRecord{
			{
				ID:            11,
				SiteID:        1,
				TaskID:        6,
				ApprovalNonce: "nonce-approved-6",
				Status:        "approved",
			},
		},
	}
	exec := executor.New(config.Config{AutoPublishEnabled: true}, store, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	q := New(store, exec, "test-worker", slog.New(slog.NewTextHandler(io.Discard, nil)))

	n, err := q.ProcessPending(context.Background(), db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}, db.AgentConfigRecord{SiteID: 1, Enabled: true}, 2)
	if err != nil || n != 1 {
		t.Fatalf("expected ProcessPending to process 1 approved task, got n=%d err=%v", n, err)
	}
	if store.consumedNonces != 1 {
		t.Fatalf("expected approved nonce to be consumed once, got %d", store.consumedNonces)
	}
	if len(store.approvals) != 1 {
		t.Fatalf("expected no duplicate pending approval created, got %d approvals", len(store.approvals))
	}
	if store.finishedStatus != "deferred" {
		t.Fatalf("expected approved task without GitHub token to finish as deferred after consuming nonce, got %q", store.finishedStatus)
	}
}

func TestQueueSerializesLiveOverrideTasksBehindActiveDeployment(t *testing.T) {
	store := &fakeQueueStore{
		tasks: []db.AgentTaskRecord{
			{
				ID:             12,
				SiteID:         1,
				ActionCategory: "meta_title",
				Title:          "Update service title",
				RiskLevel:      "medium",
				Status:         "approved",
				MaxAttempts:    3,
			},
		},
		changes: []db.GitHubChangeRecord{
			{
				ID:               5,
				SiteID:           1,
				ChangedFilesJSON: `["src/data/seo-overrides.json"]`,
				DeploymentStatus: "merged_deploying",
			},
		},
	}
	cfg := config.Config{
		AutoPublishEnabled: true,
		WebsiteRepoOwner:   "savangajera7",
		WebsiteRepoName:    "macwell",
		WebsiteRepoToken:   "pat",
	}
	gh := github.NewClient(cfg, nil)
	exec := executor.New(cfg, store, gh, nil, nil)
	exec.SetWebsiteAdapter(website.NewAdapter(cfg, gh))
	q := New(store, exec, "test-worker", slog.New(slog.NewTextHandler(io.Discard, nil)))

	n, err := q.ProcessPending(context.Background(), db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com"}, db.AgentConfigRecord{SiteID: 1, Enabled: true}, 2)
	if err != nil || n != 0 {
		t.Fatalf("expected override task to defer without executing while active deploy holds seo-overrides.json, got n=%d err=%v", n, err)
	}
	if store.releasedCalls != 1 || store.tasks[0].Status != "approved" || store.tasks[0].AttemptCount != 0 {
		t.Fatalf("expected task released cleanly back to approved with 0 attempts burned, got released=%d task=%+v", store.releasedCalls, store.tasks[0])
	}
}
