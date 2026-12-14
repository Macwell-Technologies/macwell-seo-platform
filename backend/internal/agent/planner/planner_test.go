package planner

import (
	"context"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakePlannerStore struct {
	db.Store
	findings []db.SEOFindingRecord
	kwOpps   []db.KeywordOpportunityRecord
	psi      []db.PageSpeedAuditRecord
	impacts  []db.ChangeImpactRecord
	plans    []db.AgentPlanRecord
	tasks    map[string]db.AgentTaskRecord
	seq      uint64
}

func (f *fakePlannerStore) ListSEOFindings(ctx context.Context, filter db.SEOFindingFilter) ([]db.SEOFindingRecord, int64, error) {
	return f.findings, int64(len(f.findings)), nil
}

func (f *fakePlannerStore) ListKeywordOpportunities(ctx context.Context, filter db.KeywordOppFilter) ([]db.KeywordOpportunityRecord, int64, error) {
	return f.kwOpps, int64(len(f.kwOpps)), nil
}

func (f *fakePlannerStore) ListPageSpeedAudits(ctx context.Context, siteID uint64, url, strat string, limit, offset int) ([]db.PageSpeedAuditRecord, int64, error) {
	return f.psi, int64(len(f.psi)), nil
}

func (f *fakePlannerStore) ListChangeImpacts(ctx context.Context, siteID uint64, limit int) ([]db.ChangeImpactRecord, error) {
	return f.impacts, nil
}

func (f *fakePlannerStore) ListSEOOpportunities(ctx context.Context, filter db.SEOOpportunityFilter) ([]db.SEOOpportunityRecord, int64, error) {
	return []db.SEOOpportunityRecord{}, 0, nil
}

func (f *fakePlannerStore) CreateAgentPlan(ctx context.Context, in db.AgentPlanInput) (db.AgentPlanRecord, error) {
	f.seq++
	p := db.AgentPlanRecord{ID: f.seq, SiteID: in.SiteID, PlanType: in.PlanType, Title: in.Title, Summary: in.Summary, TasksGenerated: in.TasksGenerated, GeneratedBy: in.GeneratedBy, CreatedAt: time.Now().UTC()}
	f.plans = append(f.plans, p)
	return p, nil
}

func (f *fakePlannerStore) HasRecentTaskByIdempotency(ctx context.Context, siteID uint64, key string, cooldown time.Duration) (bool, string, error) {
	if existing, ok := f.tasks[key]; ok {
		return true, existing.Status, nil
	}
	return false, "", nil
}

func (f *fakePlannerStore) EnqueueAgentTask(ctx context.Context, in db.AgentTaskInput) (db.AgentTaskRecord, bool, error) {
	if f.tasks == nil {
		f.tasks = map[string]db.AgentTaskRecord{}
	}
	if ex, ok := f.tasks[in.IdempotencyKey]; ok {
		return ex, false, nil
	}
	f.seq++
	rec := db.AgentTaskRecord{ID: f.seq, SiteID: in.SiteID, IdempotencyKey: in.IdempotencyKey, Title: in.Title, RiskLevel: in.RiskLevel, Status: in.Status}
	f.tasks[in.IdempotencyKey] = rec
	return rec, true, nil
}

func TestPlannerCreatesDeduplicatedEvidenceTasks(t *testing.T) {
	perf := uint16(64)
	store := &fakePlannerStore{
		findings: []db.SEOFindingRecord{
			{ID: 1, RuleCode: "META_DESC_MISSING", Severity: "medium", Category: "metadata", Title: "Missing description", AffectedURL: "https://macwelltechnologies.com/crm", Evidence: "empty desc", Explanation: "explain", Recommendation: "add meta description", Confidence: 0.95, MeasurementKind: "observed"},
		},
		kwOpps: []db.KeywordOpportunityRecord{
			{ID: 2, QueryText: "crm software india", AssociatedPageURL: "https://macwelltechnologies.com/crm", Impressions: 220, Clicks: 3, CTR: 0.013, AvgPosition: 7.4, OpportunityType: "low_ctr", OpportunityScore: 78, Confidence: 0.88, EstimatedEffort: "low", RecommendedAction: "Clarify snippet", Evidence: "220 impressions"},
		},
		psi: []db.PageSpeedAuditRecord{
			{ID: 3, PageURL: "https://macwelltechnologies.com/", Strategy: "mobile", Status: "completed", PerformanceScore: &perf},
		},
	}

	pl := New(store, nil)
	site := db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com"}
	acfg := db.AgentConfigRecord{SiteID: 1, Enabled: true}

	sum1, err := pl.BuildAndEnqueuePlan(context.Background(), site, acfg, "daily", nil)
	if err != nil {
		t.Fatalf("BuildAndEnqueuePlan failed: %v", err)
	}
	if sum1.TasksCreated != 3 || sum1.TasksSkipped != 0 {
		t.Fatalf("expected 3 tasks created, got %+v", sum1)
	}

	// Running planner again must skip duplicates cleanly rather than flooding the queue.
	sum2, err := pl.BuildAndEnqueuePlan(context.Background(), site, acfg, "daily", nil)
	if err != nil {
		t.Fatalf("second BuildAndEnqueuePlan failed: %v", err)
	}
	if sum2.TasksCreated != 0 || sum2.TasksSkipped != 3 {
		t.Fatalf("expected second run to skip all 3 duplicate tasks, got %+v", sum2)
	}
}
