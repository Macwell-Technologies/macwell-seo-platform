package planner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/policy"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

const taskCooldown = 7 * 24 * time.Hour

// PlanSummary reports tasks generated or deduplicated during a planning cycle.
type PlanSummary struct {
	SiteID        uint64 `json:"site_id"`
	PlanID        uint64 `json:"plan_id"`
	TasksCreated  int    `json:"tasks_created"`
	TasksSkipped  int    `json:"tasks_skipped_duplicate_or_cooldown"`
	UsedLiteLLM   bool   `json:"used_litellm"`
	FindingsSeen  int    `json:"findings_seen"`
	KeywordsSeen  int    `json:"keywords_seen"`
	PageSpeedSeen int    `json:"pagespeed_seen"`
}

// Planner converts verified crawl, technical SEO, Search Console keyword, and PageSpeed signals
// into deduplicated, risk-classified, evidence-backed tasks.
type Planner struct {
	store     db.Store
	llmClient *llm.Client
}

// New constructs a deterministic-first Planner with optional LiteLLM assistance.
func New(store db.Store, llmClient *llm.Client) *Planner {
	return &Planner{store: store, llmClient: llmClient}
}

// BuildAndEnqueuePlan evaluates all current evidence for siteID and creates an agent_plan + queued tasks.
func (p *Planner) BuildAndEnqueuePlan(ctx context.Context, site db.SiteRecord, acfg db.AgentConfigRecord, planType string, createdBy *uint64) (PlanSummary, error) {
	findings, _, err := p.store.ListSEOFindings(ctx, db.SEOFindingFilter{SiteID: site.ID, Status: "open", Limit: 50})
	if err != nil {
		return PlanSummary{}, err
	}
	kwOpps, _, err := p.store.ListKeywordOpportunities(ctx, db.KeywordOppFilter{SiteID: site.ID, Status: "open", Limit: 50})
	if err != nil {
		return PlanSummary{}, err
	}
	psiAudits, _, err := p.store.ListPageSpeedAudits(ctx, site.ID, "", "", 10, 0)
	if err != nil {
		return PlanSummary{}, err
	}
	recentImpacts, _ := p.store.ListChangeImpacts(ctx, site.ID, 15)

	regressedURLs := map[string]bool{}
	for _, imp := range recentImpacts {
		if imp.RegressionDetected && imp.TargetURL != "" {
			regressedURLs[imp.TargetURL] = true
		}
	}

	var candidates []db.AgentTaskInput

	// 1. Group actionable open technical findings by rule code so plans stay concise & structured.
	byRule := map[string][]db.SEOFindingRecord{}
	for _, f := range findings {
		if f.Severity == "info" {
			continue
		}
		byRule[f.RuleCode] = append(byRule[f.RuleCode], f)
	}

	for ruleCode, grp := range byRule {
		actionCat, effort, riskHint := mapRuleToAction(ruleCode)
		_ = riskHint
		urls := make([]string, 0, len(grp))
		for _, item := range grp {
			if item.AffectedURL != "" && len(urls) < 10 {
				urls = append(urls, item.AffectedURL)
			}
		}
		risk := policy.ClassifyAction(actionCat, len(grp))
		dec := policy.Evaluate(true, acfg, actionCat, len(grp), 0)
		reqPerm := dec.PolicyRule

		observedJSON, _ := json.Marshal(map[string]any{
			"source":         "technical_seo_auditor",
			"rule_code":      ruleCode,
			"affected_count": len(grp),
			"sample_urls":    urls,
		})
		calcJSON, _ := json.Marshal(map[string]any{
			"severity":      grp[0].Severity,
			"confidence":    grp[0].Confidence,
			"is_regression": len(urls) > 0 && regressedURLs[urls[0]],
		})
		affectedJSON, _ := json.Marshal(urls)
		propActionJSON, _ := json.Marshal(map[string]any{
			"type":        actionCat,
			"rule_code":   ruleCode,
			"target_urls": urls,
			"change_hint": grp[0].Recommendation,
		})
		valCriteriaJSON, _ := json.Marshal([]string{
			"HTTP status 200 on all affected URLs",
			fmt.Sprintf("Technical rule %s count decreases to 0 on re-audit", ruleCode),
			"No credential patterns or protected deploy/auth files touched",
		})

		idemKey := crypto.HashTokenSHA256(fmt.Sprintf("%d|rule|%s", site.ID, ruleCode))
		prioScore := severityPriority(grp[0].Severity) + float64(minInt(len(grp), 10))*1.5
		if len(urls) > 0 && regressedURLs[urls[0]] {
			prioScore += 10
		}

		refID := grp[0].ID
		candidates = append(candidates, db.AgentTaskInput{
			SiteID:                 site.ID,
			IdempotencyKey:         idemKey,
			SourceType:             "technical_finding",
			SourceRefID:            &refID,
			ActionCategory:         actionCat,
			Title:                  fmt.Sprintf("Resolve %s (%d page(s))", grp[0].Title, len(grp)),
			Description:            grp[0].Explanation,
			Evidence:               grp[0].Evidence,
			ObservedFactsJSON:      string(observedJSON),
			CalculatedMetricsJSON:  string(calcJSON),
			HeuristicNotes:         fmt.Sprintf("Rule-based deterministic technical priority (%s).", grp[0].MeasurementKind),
			AffectedURLsJSON:       string(affectedJSON),
			ExpectedBenefit:        fmt.Sprintf("Clears %d verified %s technical finding(s)", len(grp), grp[0].Category),
			Confidence:             grp[0].Confidence,
			Severity:               grp[0].Severity,
			PriorityScore:          prioScore,
			EstimatedEffort:        effort,
			RiskLevel:              risk,
			RequiredPermission:     reqPerm,
			ProposedActionJSON:     string(propActionJSON),
			ValidationCriteriaJSON: string(valCriteriaJSON),
			RollbackPlan:           fmt.Sprintf("Revert isolated Git branch/PR addressing %s without affecting unrelated commits", ruleCode),
			Status:                 "queued",
			MaxAttempts:            3,
			CreatedBy:              createdBy,
		})
	}

	// 2. Top Search Console keyword opportunities mapped cleanly to Macwell service targets.
	kwCap := minInt(len(kwOpps), 6)
	for i := 0; i < kwCap; i++ {
		kw := kwOpps[i]
		actionCat := mapKeywordToAction(kw.OpportunityType)
		risk := policy.ClassifyAction(actionCat, 1)
		urls := []string{}
		if kw.AssociatedPageURL != "" {
			urls = []string{kw.AssociatedPageURL}
		}
		affectedJSON, _ := json.Marshal(urls)
		observedJSON, _ := json.Marshal(map[string]any{
			"source":           "gsc_and_crawl",
			"query":            kw.QueryText,
			"impressions":      kw.Impressions,
			"clicks":           kw.Clicks,
			"avg_position":     kw.AvgPosition,
			"opportunity_type": kw.OpportunityType,
		})
		calcJSON, _ := json.Marshal(map[string]any{
			"opportunity_score": kw.OpportunityScore,
			"ctr":               kw.CTR,
			"is_estimate":       kw.IsEstimate,
		})
		propActionJSON, _ := json.Marshal(map[string]any{
			"type":        actionCat,
			"query":       kw.QueryText,
			"target_url":  kw.AssociatedPageURL,
			"change_hint": kw.RecommendedAction,
		})
		valCriteriaJSON, _ := json.Marshal([]string{
			"Landing page returns HTTP 200 with updated clear metadata or internal links",
			"No keyword stuffing, fabricated claims, or doorway page duplication",
		})
		idemKey := crypto.HashTokenSHA256(fmt.Sprintf("%d|kw|%s|%s", site.ID, kw.OpportunityType, strings.ToLower(kw.QueryText)))
		refID := kw.ID
		sev := "medium"
		if kw.OpportunityScore >= 75 {
			sev = "high"
		}

		candidates = append(candidates, db.AgentTaskInput{
			SiteID:                 site.ID,
			IdempotencyKey:         idemKey,
			SourceType:             "keyword_opportunity",
			SourceRefID:            &refID,
			ActionCategory:         actionCat,
			Title:                  fmt.Sprintf("Optimize [%s] for query %q", kw.OpportunityType, kw.QueryText),
			Description:            kw.RecommendedAction,
			Evidence:               kw.Evidence,
			ObservedFactsJSON:      string(observedJSON),
			CalculatedMetricsJSON:  string(calcJSON),
			HeuristicNotes:         fmt.Sprintf("Derived from GSC 28d metrics (confidence %.2f).", kw.Confidence),
			AffectedURLsJSON:       string(affectedJSON),
			ExpectedBenefit:        fmt.Sprintf("Targets existing search demand (%d impressions) aligned with %s", kw.Impressions, safePillar(kw.ServicePillarName)),
			Confidence:             kw.Confidence,
			Severity:               sev,
			PriorityScore:          kw.OpportunityScore,
			EstimatedEffort:        kw.EstimatedEffort,
			RiskLevel:              risk,
			RequiredPermission:     "policy_evaluated",
			ProposedActionJSON:     string(propActionJSON),
			ValidationCriteriaJSON: string(valCriteriaJSON),
			RollbackPlan:           fmt.Sprintf("Revert PR updating snippet or links for %s", kw.AssociatedPageURL),
			Status:                 "queued",
			MaxAttempts:            3,
			CreatedBy:              createdBy,
		})
	}

	// 3. PageSpeed Insights v5 lab degradation warnings -> diagnostic improvement proposal.
	for _, psi := range psiAudits {
		if psi.Status != "completed" || psi.PerformanceScore == nil || *psi.PerformanceScore >= 75 {
			continue
		}
		idemKey := crypto.HashTokenSHA256(fmt.Sprintf("%d|psi|%s|%s", site.ID, psi.Strategy, psi.PageURL))
		refID := psi.ID
		affectedJSON, _ := json.Marshal([]string{psi.PageURL})
		obsJSON, _ := json.Marshal(map[string]any{
			"source":            "pagespeed_insights_v5_lab",
			"strategy":          psi.Strategy,
			"performance_score": *psi.PerformanceScore,
			"lab_lcp_ms":        psi.LabLCPMS,
			"lab_cls":           psi.LabCLS,
			"field_available":   psi.FieldAvailable,
		})
		candidates = append(candidates, db.AgentTaskInput{
			SiteID:             site.ID,
			IdempotencyKey:     idemKey,
			SourceType:         "pagespeed",
			SourceRefID:        &refID,
			ActionCategory:     "service_page_rewrite",
			Title:              fmt.Sprintf("Investigate %s PageSpeed lab score (%d/100) on %s", psi.Strategy, *psi.PerformanceScore, psi.PageURL),
			Description:        "Lighthouse lab telemetry indicates elevated LCP/CLS or blocking assets.",
			Evidence:           fmt.Sprintf("PSI v5 (%s lab) performance_score=%d, field_available=%v", psi.Strategy, *psi.PerformanceScore, psi.FieldAvailable),
			ObservedFactsJSON:  string(obsJSON),
			HeuristicNotes:     "Lighthouse lab measurement (not a direct ranking guarantee); requires approval before template edits.",
			AffectedURLsJSON:   string(affectedJSON),
			ExpectedBenefit:    "Reduces Core Web Vitals bottlenecks and layout shift on key landing pages",
			Confidence:         0.88,
			Severity:           "medium",
			PriorityScore:      65,
			EstimatedEffort:    "high",
			RiskLevel:          policy.RiskMedium,
			RequiredPermission: "medium_risk_requires_approval",
			RollbackPlan:       "Revert asset/component PR if post-deploy PSI probe regresses",
			Status:             "queued",
			MaxAttempts:        2,
			CreatedBy:          createdBy,
		})
		break
	}

	// 4. Competitor content/service pillar gaps -> low-risk factual website SEO clarity tasks.
	if compOpps, _, oErr := p.store.ListSEOOpportunities(ctx, db.SEOOpportunityFilter{SiteID: site.ID, Category: "competitor_content_gap", Status: "open", Limit: 10}); oErr == nil {
		for _, co := range compOpps {
			idemKey := crypto.HashTokenSHA256(fmt.Sprintf("%d|comp_gap|%s", site.ID, co.OpportunityKey))
			refID := co.ID
			actionCat := "content_factual_clarity"
			candidates = append(candidates, db.AgentTaskInput{
				SiteID:             site.ID,
				IdempotencyKey:     idemKey,
				SourceType:         "competitor_gap",
				SourceRefID:        &refID,
				ActionCategory:     actionCat,
				Title:              co.Title,
				Description:        co.RecommendedAction,
				Evidence:           co.Evidence,
				ObservedFactsJSON:  co.ScoreInputsJSON,
				AffectedURLsJSON:   co.AffectedPagesJSON,
				ExpectedBenefit:    co.ExpectedBenefit,
				Confidence:         co.Confidence,
				Severity:           "medium",
				PriorityScore:      co.PriorityScore,
				EstimatedEffort:    "low",
				RiskLevel:          policy.ClassifyAction(actionCat, 1),
				RequiredPermission: "policy_evaluated",
				RollbackPlan:       "Revert src/data/seo-overrides.json PR if post-deploy probe or Search Console regresses.",
				Status:             "queued",
				MaxAttempts:        3,
				CreatedBy:          createdBy,
			})
		}
	}

	genBy := "deterministic"
	summaryText := fmt.Sprintf("Evaluated %d open findings, %d keyword opportunities, %d PSI audits. Generated %d candidate task(s).", len(findings), len(kwOpps), len(psiAudits), len(candidates))
	usedLLM := false

	// Optional bounded LiteLLM narrative assist (never alters deterministic risk/policy or invents numbers).
	if len(candidates) > 0 && p.llmClient != nil && p.llmClient.IsConfigured() {
		topSample, _ := json.Marshal(candidates[:minInt(len(candidates), 4)])
		sid := site.ID
		if res, err := p.llmClient.AnalyzeUntrustedSEOData(
			ctx, &sid, "plan_summary",
			"Write a concise 2-sentence prioritized rationale for these verified SEO candidates without inventing numbers.",
			string(topSample),
		); err == nil && strings.TrimSpace(res.Content) != "" {
			genBy = "litellm_assisted"
			usedLLM = true
			candidates[0].AISuggestion = res.Content
			summaryText += " AI explanation attached as advisory note."
		}
	}

	if planType == "" {
		planType = "daily"
	}
	evSnap, _ := json.Marshal(map[string]any{
		"open_findings":  len(findings),
		"keyword_opps":   len(kwOpps),
		"pagespeed_runs": len(psiAudits),
	})
	planRec, err := p.store.CreateAgentPlan(ctx, db.AgentPlanInput{
		SiteID:               site.ID,
		PlanType:             planType,
		Title:                fmt.Sprintf("Autonomous %s SEO Plan (%s)", strings.ToUpper(planType[:1])+planType[1:], time.Now().UTC().Format("2006-01-02")),
		Summary:              summaryText,
		TasksGenerated:       uint32(len(candidates)), // #nosec G115 -- bounded candidate slice
		EvidenceSnapshotJSON: string(evSnap),
		GeneratedBy:          genBy,
	})
	if err != nil {
		return PlanSummary{}, err
	}

	createdCnt := 0
	skippedCnt := 0
	for _, c := range candidates {
		recent, _, _ := p.store.HasRecentTaskByIdempotency(ctx, site.ID, c.IdempotencyKey, taskCooldown)
		if recent {
			skippedCnt++
			continue
		}
		pid := planRec.ID
		c.PlanID = &pid
		if _, created, err := p.store.EnqueueAgentTask(ctx, c); err == nil {
			if created {
				createdCnt++
			} else {
				skippedCnt++
			}
		}
	}

	return PlanSummary{
		SiteID:        site.ID,
		PlanID:        planRec.ID,
		TasksCreated:  createdCnt,
		TasksSkipped:  skippedCnt,
		UsedLiteLLM:   usedLLM,
		FindingsSeen:  len(findings),
		KeywordsSeen:  len(kwOpps),
		PageSpeedSeen: len(psiAudits),
	}, nil
}

func mapRuleToAction(ruleCode string) (actionCat, effort, risk string) {
	switch {
	case ruleCode == "META_TITLE_MISSING" || ruleCode == "META_TITLE_DUPLICATE" || ruleCode == "META_TITLE_LENGTH":
		return "meta_title", "low", policy.RiskLow
	case ruleCode == "META_DESC_MISSING" || ruleCode == "META_DESC_DUPLICATE" || ruleCode == "META_DESC_LENGTH":
		return "meta_description", "low", policy.RiskLow
	case ruleCode == "IDX_BROKEN_INTERNAL_LINK":
		return "broken_internal_link", "low", policy.RiskLow
	case ruleCode == "CONTENT_LOW_INTERNAL_LINKS" || ruleCode == "IDX_ORPHAN_PAGE":
		return "internal_link", "low", policy.RiskLow
	case ruleCode == "IMG_MISSING_ALT" || ruleCode == "IMG_EMPTY_ALT":
		return "image_alt", "low", policy.RiskLow
	case ruleCode == "SCHEMA_INVALID_JSON" || ruleCode == "SCHEMA_INVALID_STRUCTURE":
		return "json_ld_syntax", "low", policy.RiskLow
	case ruleCode == "IDX_MISSING_CANONICAL" || ruleCode == "IDX_CANONICAL_MISMATCH":
		return "canonical_change", "medium", policy.RiskMedium
	case ruleCode == "IDX_REDIRECT_CHAIN" || ruleCode == "IDX_REDIRECT_LOOP":
		return "redirect_change", "medium", policy.RiskMedium
	case ruleCode == "CONTENT_H1_MISSING" || ruleCode == "CONTENT_H1_MULTIPLE" || ruleCode == "CONTENT_HEADING_HIERARCHY":
		return "heading_hierarchy", "low", policy.RiskLow
	default:
		return "metadata_fix", "medium", policy.RiskLow
	}
}

func mapKeywordToAction(oppType string) string {
	switch oppType {
	case "low_ctr":
		return "meta_description"
	case "missing_internal_link":
		return "internal_link"
	case "missing_dedicated_page", "service_content_gap", "cannibalization":
		return "service_page_rewrite"
	default:
		return "meta_title"
	}
}

func severityPriority(sev string) float64 {
	switch sev {
	case "critical":
		return 90
	case "high":
		return 78
	case "medium":
		return 60
	default:
		return 40
	}
}

func safePillar(p string) string {
	if strings.TrimSpace(p) == "" {
		return "Macwell core services"
	}
	return p
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
