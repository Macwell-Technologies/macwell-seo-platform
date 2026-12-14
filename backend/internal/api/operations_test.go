package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

var (
	memOpsBriefs    = map[uint64]db.ContentBriefRecord{}
	memOpsCalendar  = map[uint64]db.ContentCalendarItemRecord{}
	memOpsLinks     = map[uint64]db.InternalLinkSuggestionRecord{}
	memOpsBacklinks = map[uint64]db.BacklinkOpportunityRecord{}
	memOpsReports   = map[uint64]db.SEOReportRecord{}
)

func (m *memoryStore) CreateContentBrief(ctx context.Context, in db.ContentBriefInput) (db.ContentBriefRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.seqCounter++
	rec := db.ContentBriefRecord{
		ID: m.seqCounter, SiteID: in.SiteID, ServicePillarID: in.ServicePillarID,
		Title: in.Title, TargetSlug: in.TargetSlug, SearchIntent: in.SearchIntent,
		PrimaryKeyword: in.PrimaryKeyword, OutlineJSON: in.OutlineJSON, FAQSuggestionsJSON: in.FAQSuggestionsJSON,
		GeneratedBy: in.GeneratedBy, Status: in.Status, CreatedBy: in.CreatedBy,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	memOpsBriefs[rec.ID] = rec
	return rec, nil
}
func (m *memoryStore) ListContentBriefs(ctx context.Context, siteID uint64, limit int) ([]db.ContentBriefRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	out := []db.ContentBriefRecord{}
	for _, r := range memOpsBriefs {
		if r.SiteID == siteID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memoryStore) UpdateContentBriefStatus(ctx context.Context, id uint64, status string) (db.ContentBriefRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	rec, ok := memOpsBriefs[id]
	if !ok {
		return db.ContentBriefRecord{}, db.ErrNotFound
	}
	rec.Status = status
	memOpsBriefs[id] = rec
	return rec, nil
}
func (m *memoryStore) CreateContentCalendarItem(ctx context.Context, in db.ContentCalendarItemInput) (db.ContentCalendarItemRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.seqCounter++
	st := in.Status
	if st == "" {
		st = "planned"
	}
	rec := db.ContentCalendarItemRecord{
		ID: m.seqCounter, SiteID: in.SiteID, BriefID: in.BriefID, Title: in.Title,
		TargetURL: in.TargetURL, ScheduledDate: in.ScheduledDate, Status: st,
		AssignedUserID: in.AssignedUserID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	memOpsCalendar[rec.ID] = rec
	return rec, nil
}
func (m *memoryStore) ListContentCalendarItems(ctx context.Context, siteID uint64, limit int) ([]db.ContentCalendarItemRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	out := []db.ContentCalendarItemRecord{}
	for _, r := range memOpsCalendar {
		if r.SiteID == siteID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memoryStore) UpdateContentCalendarItem(ctx context.Context, id uint64, status string, scheduledDate *time.Time) (db.ContentCalendarItemRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	rec, ok := memOpsCalendar[id]
	if !ok {
		return db.ContentCalendarItemRecord{}, db.ErrNotFound
	}
	rec.Status = status
	if scheduledDate != nil {
		rec.ScheduledDate = scheduledDate
	}
	memOpsCalendar[id] = rec
	return rec, nil
}
func (m *memoryStore) SaveInternalLinkSuggestions(ctx context.Context, siteID uint64, items []db.InternalLinkSuggestionInput) (int, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	n := 0
	for _, it := range items {
		m.seqCounter++
		memOpsLinks[m.seqCounter] = db.InternalLinkSuggestionRecord{
			ID: m.seqCounter, SiteID: siteID, SourceURL: it.SourceURL, TargetURL: it.TargetURL,
			SuggestedAnchor: it.SuggestedAnchor, RelevanceScore: it.RelevanceScore, Rationale: it.Rationale,
			Status: "suggested", CreatedAt: time.Now().UTC(),
		}
		n++
	}
	return n, nil
}
func (m *memoryStore) ListInternalLinkSuggestions(ctx context.Context, siteID uint64, limit int) ([]db.InternalLinkSuggestionRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	out := []db.InternalLinkSuggestionRecord{}
	for _, r := range memOpsLinks {
		if r.SiteID == siteID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memoryStore) UpdateInternalLinkSuggestionStatus(ctx context.Context, id uint64, status string) (db.InternalLinkSuggestionRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	rec, ok := memOpsLinks[id]
	if !ok {
		return db.InternalLinkSuggestionRecord{}, db.ErrNotFound
	}
	rec.Status = status
	memOpsLinks[id] = rec
	return rec, nil
}
func (m *memoryStore) UpsertBacklinkOpportunity(ctx context.Context, in db.BacklinkOpportunityInput) (db.BacklinkOpportunityRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	for _, r := range memOpsBacklinks {
		if r.SiteID == in.SiteID && r.Domain == in.Domain {
			return r, nil
		}
	}
	m.seqCounter++
	st := in.OutreachStatus
	if st == "" {
		st = "identified"
	}
	rec := db.BacklinkOpportunityRecord{
		ID: m.seqCounter, SiteID: in.SiteID, Domain: in.Domain, OpportunityURL: in.OpportunityURL,
		Category: in.Category, ContactEmail: in.ContactEmail, OutreachStatus: st,
		DraftSubject: in.DraftSubject, DraftBody: in.DraftBody, Notes: in.Notes,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	memOpsBacklinks[rec.ID] = rec
	return rec, nil
}
func (m *memoryStore) ListBacklinkOpportunities(ctx context.Context, siteID uint64, limit int) ([]db.BacklinkOpportunityRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	out := []db.BacklinkOpportunityRecord{}
	for _, r := range memOpsBacklinks {
		if r.SiteID == siteID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memoryStore) UpdateBacklinkOpportunity(ctx context.Context, id uint64, status, draftSubject, draftBody, notes string) (db.BacklinkOpportunityRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	rec, ok := memOpsBacklinks[id]
	if !ok {
		return db.BacklinkOpportunityRecord{}, db.ErrNotFound
	}
	rec.OutreachStatus = status
	rec.DraftSubject = draftSubject
	rec.DraftBody = draftBody
	rec.Notes = notes
	memOpsBacklinks[id] = rec
	return rec, nil
}
func (m *memoryStore) ListBacklinkRecords(ctx context.Context, siteID uint64, limit int) ([]db.BacklinkRecord, error) {
	return []db.BacklinkRecord{}, nil
}
func (m *memoryStore) CreateSEOReport(ctx context.Context, in db.SEOReportInput) (db.SEOReportRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	m.seqCounter++
	rec := db.SEOReportRecord{
		ID: m.seqCounter, SiteID: in.SiteID, PeriodType: in.PeriodType,
		PeriodStart: in.PeriodStart, PeriodEnd: in.PeriodEnd, ReportJSON: in.ReportJSON,
		CreatedAt: time.Now().UTC(),
	}
	memOpsReports[rec.ID] = rec
	return rec, nil
}
func (m *memoryStore) ListSEOReports(ctx context.Context, siteID uint64, limit int) ([]db.SEOReportRecord, error) {
	memPhase5Mu.Lock()
	defer memPhase5Mu.Unlock()
	out := []db.SEOReportRecord{}
	for _, r := range memOpsReports {
		if r.SiteID == siteID {
			out = append(out, r)
		}
	}
	return out, nil
}

func TestOperationsModulesEndToEnd(t *testing.T) {
	store := newMemoryStore()
	store.sites = append(store.sites, db.SiteRecord{
		ID: 1, Domain: "macwelltechnologies.com", BaseURL: "https://macwelltechnologies.com", DisplayName: "Macwell", IsPrimary: true,
	})
	handler := NewRouter(testConfig(), slog.New(slog.NewTextHandler(io.Discard, nil)), store)

	reqL := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"admin@macwelltechnologies.com","password":"AdminSecretPass123!"}`))
	resL := httptest.NewRecorder()
	handler.ServeHTTP(resL, reqL)
	cookie := resL.Result().Cookies()[0]

	// 1. Content brief generation + status update
	reqB := httptest.NewRequest(http.MethodPost, "/api/v1/content/briefs/generate", bytes.NewBufferString(`{"site_id":1,"title":"Custom SaaS Engineering Guide","primary_keyword":"saas product development india","search_intent":"commercial"}`))
	reqB.Header.Set("Content-Type", "application/json")
	reqB.AddCookie(cookie)
	recB := httptest.NewRecorder()
	handler.ServeHTTP(recB, reqB)
	if recB.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/content/briefs/generate failed: %d %s", recB.Code, recB.Body.String())
	}

	// 2. Content calendar item creation
	reqCal := httptest.NewRequest(http.MethodPost, "/api/v1/content/calendar", bytes.NewBufferString(`{"site_id":1,"title":"Publish SaaS Architecture Guide","target_url":"/blog/saas-architecture","scheduled_date":"2026-12-20"}`))
	reqCal.Header.Set("Content-Type", "application/json")
	reqCal.AddCookie(cookie)
	recCal := httptest.NewRecorder()
	handler.ServeHTTP(recCal, reqCal)
	if recCal.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/content/calendar failed: %d %s", recCal.Code, recCal.Body.String())
	}

	// 3. Backlinks discovery
	reqBack := httptest.NewRequest(http.MethodPost, "/api/v1/backlinks/discover", bytes.NewBufferString(`{"site_id":1}`))
	reqBack.Header.Set("Content-Type", "application/json")
	reqBack.AddCookie(cookie)
	recBack := httptest.NewRecorder()
	handler.ServeHTTP(recBack, reqBack)
	if recBack.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/backlinks/discover failed: %d %s", recBack.Code, recBack.Body.String())
	}

	// 4. Generate SEO report
	reqRep := httptest.NewRequest(http.MethodPost, "/api/v1/reports/generate", bytes.NewBufferString(`{"site_id":1,"period_type":"monthly"}`))
	reqRep.Header.Set("Content-Type", "application/json")
	reqRep.AddCookie(cookie)
	recRep := httptest.NewRecorder()
	handler.ServeHTTP(recRep, reqRep)
	if recRep.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/reports/generate failed: %d %s", recRep.Code, recRep.Body.String())
	}
	var repOut struct {
		Report db.SEOReportRecord `json:"report"`
	}
	_ = json.Unmarshal(recRep.Body.Bytes(), &repOut)
	if repOut.Report.SiteID != 1 || repOut.Report.PeriodType != "monthly" {
		t.Fatalf("unexpected report output: %+v", repOut.Report)
	}
}
