package queue

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/executor"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

const defaultTaskTimeout = 3 * time.Minute

// Queue processes persistent agent tasks with DB lease claiming, retries, backoff with jitter, and crash recovery.
type Queue struct {
	store    db.Store
	exec     *executor.Executor
	workerID string
	log      *slog.Logger
}

// New constructs a bounded persistent Queue processor.
func New(store db.Store, exec *executor.Executor, workerID string, log *slog.Logger) *Queue {
	return &Queue{store: store, exec: exec, workerID: workerID, log: log}
}

// RecoverExpiredLocks releases stale task and schedule locks left behind by prior restarts.
func (q *Queue) RecoverExpiredLocks(ctx context.Context) (int64, error) {
	return q.store.RecoverExpiredAgentLocks(ctx, time.Now().UTC())
}

type taskQueueReleaser interface {
	ReleaseTaskBackToQueue(ctx context.Context, taskID uint64, status string, delay time.Duration, reason string) error
}

// ProcessPending claims up to concurrency tasks due now and executes them boundedly.
func (q *Queue) ProcessPending(ctx context.Context, site db.SiteRecord, acfg db.AgentConfigRecord, concurrency int) (int, error) {
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > 4 {
		concurrency = 4
	}
	tasks, err := q.store.ClaimDueAgentTasks(ctx, q.workerID, time.Now().UTC(), 5*time.Minute, concurrency)
	if err != nil {
		return 0, err
	}
	if len(tasks) == 0 {
		return 0, nil
	}

	var wg sync.WaitGroup
	processed := 0
	var mu sync.Mutex
	activeOverrideCache := map[uint64]bool{}
	batchOverrideScheduled := map[uint64]bool{}

	for _, task := range tasks {
		if ctx.Err() != nil {
			_ = q.store.UpdateAgentTaskStatus(context.WithoutCancel(ctx), task.ID, "queued", "worker shutting down")
			continue
		}
		// Prevent two concurrent/unmerged PRs from editing src/data/seo-overrides.json simultaneously.
		if q.exec != nil && q.exec.IsLiveOverrideCategory(task.ActionCategory) {
			active, seen := activeOverrideCache[task.SiteID]
			blocker := ""
			if !seen {
				active, blocker = q.exec.HasActiveOverrideChange(ctx, task.SiteID)
				activeOverrideCache[task.SiteID] = active
			}
			if active || batchOverrideScheduled[task.SiteID] {
				restoreStatus := task.PreClaimStatus
				if restoreStatus != "approved" {
					restoreStatus = "queued"
				}
				reason := "Waiting for active seo-overrides.json deployment to finish before opening next PR"
				if blocker != "" {
					reason = "Waiting for active seo-overrides.json deployment (" + blocker + ") to finish"
				}
				if rel, ok := q.store.(taskQueueReleaser); ok {
					_ = rel.ReleaseTaskBackToQueue(context.WithoutCancel(ctx), task.ID, restoreStatus, 20*time.Second, reason)
				} else {
					_ = q.store.UpdateAgentTaskStatus(context.WithoutCancel(ctx), task.ID, restoreStatus, reason)
				}
				continue
			}
			batchOverrideScheduled[task.SiteID] = true
		}

		wg.Add(1)
		go func(t db.AgentTaskRecord) {
			defer wg.Done()
			localSite := site
			if t.SiteID != localSite.ID {
				if s, err := q.store.GetSiteByID(ctx, t.SiteID); err == nil {
					localSite = s
				}
			}
			q.executeOne(ctx, localSite, acfg, t)
			mu.Lock()
			processed++
			mu.Unlock()
		}(task)
	}
	wg.Wait()
	return processed, nil
}

func (q *Queue) executeOne(ctx context.Context, site db.SiteRecord, acfg db.AgentConfigRecord, task db.AgentTaskRecord) {
	persistCtx := context.WithoutCancel(ctx)
	attemptID, err := q.store.RecordTaskAttemptStart(persistCtx, task.ID, task.AttemptCount, q.workerID)
	if err != nil && q.log != nil {
		q.log.Warn("failed to record task attempt start", "task_id", task.ID, "error", err)
	}

	taskCtx, cancel := context.WithTimeout(ctx, defaultTaskTimeout)
	defer cancel()

	res, execErr := q.exec.ExecuteTask(taskCtx, site, acfg, task)
	if execErr != nil {
		// Exponential backoff with bounded jitter up to 30 minutes
		baseSec := uint32(30)
		shift := uint(0)
		if task.AttemptCount > 1 {
			shift = uint(task.AttemptCount - 1)
		}
		if shift > 6 {
			shift = 6
		}
		backoffSec := baseSec * (1 << shift)
		jitter := rand.Uint32N(15) // #nosec G404 -- non-cryptographic retry jitter
		totalBackoff := backoffSec + jitter
		nextTry := time.Now().UTC().Add(time.Duration(totalBackoff) * time.Second)

		nextStatus := "queued"
		attemptStatus := "retrying"
		if task.AttemptCount >= task.MaxAttempts || ((task.Status == "approved" || task.PreClaimStatus == "approved") && res.TaskStatus == "failed") {
			nextStatus = "failed"
			attemptStatus = "failed"
		}
		if ctx.Err() != nil {
			nextStatus = "queued"
			attemptStatus = "cancelled"
		}
		if attemptID > 0 {
			_ = q.store.FinishTaskAttemptAndUpdateTask(
				persistCtx, attemptID, task.ID, attemptStatus, nextStatus,
				totalBackoff, &nextTry, execErr.Error(), "",
			)
		} else {
			_ = q.store.UpdateAgentTaskStatus(persistCtx, task.ID, nextStatus, execErr.Error())
		}
		return
	}

	details := fmt.Sprintf(`{"details":%q,"change_id":%d}`, res.Details, res.ChangeID)
	if attemptID > 0 {
		_ = q.store.FinishTaskAttemptAndUpdateTask(
			persistCtx, attemptID, task.ID, "succeeded", res.TaskStatus,
			0, nil, "", details,
		)
	} else {
		_ = q.store.UpdateAgentTaskStatus(persistCtx, task.ID, res.TaskStatus, "")
	}
}
