package agent

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakeSupStore struct {
	db.Store
	hbCount atomic.Int32
	stopped atomic.Bool
}

func (f *fakeSupStore) RecoverExpiredAgentLocks(ctx context.Context, now time.Time) (int64, error) {
	return 0, nil
}

func (f *fakeSupStore) ListSites(ctx context.Context) ([]db.SiteRecord, error) {
	return nil, nil
}

func (f *fakeSupStore) ClaimDueAgentJobs(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]db.AgentScheduledJobRecord, error) {
	return nil, nil
}

func (f *fakeSupStore) UpsertWorkerHeartbeat(ctx context.Context, rec db.WorkerHeartbeatRecord) error {
	f.hbCount.Add(1)
	if rec.Status == "stopped" {
		f.stopped.Store(true)
	}
	return nil
}

func TestSupervisorStartHeartbeatAndGracefulShutdown(t *testing.T) {
	store := &fakeSupStore{}
	cfg := config.Config{
		AgentEnabled:       true,
		AgentTimezone:      "Asia/Kolkata",
		AgentPollInterval:  25 * time.Millisecond,
		AgentMemoryLimitMB: 2048,
		AgentCPULoadLimit:  32,
	}
	sup := NewSupervisor(Dependencies{
		Config: cfg,
		Store:  store,
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sup.Start(ctx)
	time.Sleep(80 * time.Millisecond)

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer stopCancel()
	sup.Shutdown(stopCtx)

	if store.hbCount.Load() == 0 {
		t.Fatal("expected supervisor to emit heartbeats while running")
	}
	if !store.stopped.Load() {
		t.Fatal("expected supervisor graceful shutdown to emit final 'stopped' heartbeat")
	}
}
