package scheduler

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakeSchedStore struct {
	db.Store
	sites    []db.SiteRecord
	acfg     db.AgentConfigRecord
	jobs     map[string]db.AgentScheduledJobRecord
	execs    []db.AgentJobExecutionRecord
	claimN   atomic.Int32
	finished int
}

func (f *fakeSchedStore) GetSiteByID(ctx context.Context, id uint64) (db.SiteRecord, error) {
	return db.SiteRecord{ID: id, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}, nil
}

func (f *fakeSchedStore) GetOrCreateAgentConfig(ctx context.Context, siteID uint64, def db.AgentConfigInput) (db.AgentConfigRecord, error) {
	if f.acfg.SiteID == 0 {
		f.acfg = db.AgentConfigRecord{SiteID: siteID, Enabled: true, Timezone: "Asia/Kolkata", MemorySoftLimitMB: 4096, CPULoadThreshold: 32}
	}
	return f.acfg, nil
}

func (f *fakeSchedStore) SeedAgentScheduledJobs(ctx context.Context, siteID uint64, jobs []db.AgentScheduledJobInput) error {
	if f.jobs == nil {
		f.jobs = map[string]db.AgentScheduledJobRecord{}
	}
	for i, j := range jobs {
		f.jobs[j.JobKey] = db.AgentScheduledJobRecord{
			ID: uint64(i + 1), SiteID: siteID, JobKey: j.JobKey, Cadence: j.Cadence, ScheduleSpec: j.ScheduleSpec,
			Timezone: j.Timezone, IsEnabled: j.IsEnabled, NextRunAt: j.NextRunAt, TimeoutSeconds: j.TimeoutSeconds,
		}
	}
	return nil
}

func (f *fakeSchedStore) ClaimDueAgentJobs(ctx context.Context, workerID string, now time.Time, lease time.Duration, limit int) ([]db.AgentScheduledJobRecord, error) {
	if f.claimN.Add(1) > 1 {
		return nil, nil
	}
	return []db.AgentScheduledJobRecord{f.jobs["uptime_health_5m"]}, nil
}

func (f *fakeSchedStore) CreateAgentJobExecution(ctx context.Context, in db.AgentJobExecutionInput) (db.AgentJobExecutionRecord, error) {
	rec := db.AgentJobExecutionRecord{ID: uint64(len(f.execs) + 1), JobID: in.JobID, SiteID: in.SiteID, JobKey: in.JobKey, TriggerType: in.TriggerType, Status: in.Status}
	f.execs = append(f.execs, rec)
	return rec, nil
}

func (f *fakeSchedStore) FinishAgentJobExecution(ctx context.Context, execID, jobID uint64, status string, nextRunAt time.Time, summaryJSON, notes, errMsg string, durationMS uint32) error {
	f.finished++
	return nil
}

func TestSchedulerDefaultsISTAndNoDuplicateExecution(t *testing.T) {
	ist := time.FixedZone("IST", 5*3600+1800)
	baseUTC := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC) // 05:30 IST

	dailyNext := ComputeNextRun("daily", "06:00 IST", ist, baseUTC)
	if !dailyNext.Equal(time.Date(2026, 12, 14, 0, 30, 0, 0, time.UTC)) {
		t.Fatalf("expected 06:00 IST == 00:30 UTC same day, got %s", dailyNext)
	}

	store := &fakeSchedStore{}
	sched := New(store, "w1", "Asia/Kolkata", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := sched.EnsureSiteDefaults(context.Background(), db.SiteRecord{ID: 1}, "Macwell-Technologies", "macwell-seo-platform", "main"); err != nil {
		t.Fatalf("EnsureSiteDefaults failed: %v", err)
	}
	if len(store.jobs) != 12 {
		t.Fatalf("expected 12 default IST jobs seeded, got %d", len(store.jobs))
	}

	var calls int
	handler := func(ctx context.Context, site db.SiteRecord, acfg db.AgentConfigRecord, job db.AgentScheduledJobRecord) (string, string, string, error) {
		calls++
		return "succeeded", `{"ok":true}`, "checked", nil
	}

	ran1, err := sched.RunDueJobs(context.Background(), 5, handler)
	if err != nil || ran1 != 1 || calls != 1 || store.finished != 1 {
		t.Fatalf("expected first tick to run 1 job cleanly: ran1=%d calls=%d finished=%d err=%v", ran1, calls, store.finished, err)
	}
	// Concurrent/second claim sees empty due queue (no duplicate execution).
	ran2, err := sched.RunDueJobs(context.Background(), 5, handler)
	if err != nil || ran2 != 0 || calls != 1 {
		t.Fatalf("expected second tick to skip already-locked job: ran2=%d calls=%d", ran2, calls)
	}
}
