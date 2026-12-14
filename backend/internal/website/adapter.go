package website

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/agent/llm"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/github"
)

// OverridesFilePath is the structured Next.js SEO metadata override file managed in the website repo.
const OverridesFilePath = "src/data/seo-overrides.json"

// RouteOverride defines validated SEO metadata adjustments for a specific Next.js route.
type RouteOverride struct {
	Title         string `json:"title,omitempty"`
	Description   string `json:"description,omitempty"`
	Keywords      string `json:"keywords,omitempty"`
	UpdatedByTask uint64 `json:"updated_by_task,omitempty"`
	UpdatedAt     string `json:"updated_at,omitempty"`
	EvidenceNote  string `json:"evidence_note,omitempty"`
}

// SEOOverridesDocument holds all live route SEO overrides applied to the Next.js site.
type SEOOverridesDocument struct {
	SchemaVersion int                      `json:"schema_version"`
	UpdatedAt     string                   `json:"updated_at"`
	Routes        map[string]RouteOverride `json:"routes"`
}

// KnownNextJSTSSEOFiles lists the inspected SEO-critical files in the separate
// Next.js TypeScript + pnpm website repository (Macwell website).
var KnownNextJSTSSEOFiles = []string{
	"package.json",
	"src/config/seo.ts",
	"src/config/site.ts",
	"src/lib/metadata.ts",
	"src/lib/structured-data.ts",
	"src/app/sitemap.ts",
	"src/app/robots.txt/route.ts",
}

var websiteFacingCategories = map[string]bool{
	"meta_title":              true,
	"meta_description":        true,
	"metadata_fix":            true,
	"image_alt":               true,
	"internal_link":           true,
	"broken_internal_link":    true,
	"structured_data":         true,
	"json_ld_syntax":          true,
	"canonical_update":        true,
	"canonical_change":        true,
	"redirect_change":         true,
	"content_improvement":     true,
	"content_factual_clarity": true,
	"competitor_content_gap":  true,
	"sitemap_update":          true,
	"sitemap_fix":             true,
	"heading_hierarchy":       true,
}

// Status reports live inspection and readiness of the separate website repository adapter.
// No tokens or private credentials are ever included.
type Status struct {
	Configured         bool     `json:"configured"`
	SetupState         string   `json:"setup_state"` // connected | setup_required | error
	RepoOwner          string   `json:"repo_owner,omitempty"`
	RepoName           string   `json:"repo_name,omitempty"`
	BaseBranch         string   `json:"base_branch"`
	Framework          string   `json:"framework"`
	PROnly             bool     `json:"pr_only"`
	Connected          bool     `json:"connected"`
	Private            bool     `json:"private"`
	HeadSHA            string   `json:"head_sha,omitempty"`
	DetectedSEOFiles   []string `json:"detected_seo_files,omitempty"`
	BuildCommands      []string `json:"build_commands"`
	DeploymentWorkflow string   `json:"deployment_workflow"`
	Summary            string   `json:"summary"`
	Error              string   `json:"error,omitempty"`
}

// Adapter safely connects the SEO platform to the separate Macwell website repository
// without mixing its credentials or bypassing pull-request protections.
type Adapter struct {
	cfg config.Config
	gh  *github.Client
}

// NewAdapter creates a separate website repository adapter.
func NewAdapter(cfg config.Config, gh *github.Client) *Adapter {
	return &Adapter{cfg: cfg, gh: gh}
}

// IsConfigured reports whether separate website repository credentials are configured.
func (a *Adapter) IsConfigured() bool {
	return a != nil && a.cfg.WebsiteRepoConfigured() && a.gh != nil
}

// TargetSpec returns the authorized website repository owner, name, base branch, and PR policy.
func (a *Adapter) TargetSpec() (owner, repo, baseBranch string, prOnly bool) {
	if a == nil {
		return "", "", "main", true
	}
	branch := strings.TrimSpace(a.cfg.WebsiteRepoBranch)
	if branch == "" {
		branch = "main"
	}
	return strings.TrimSpace(a.cfg.WebsiteRepoOwner), strings.TrimSpace(a.cfg.WebsiteRepoName), branch, a.cfg.WebsitePROnly
}

// TargetsWebsiteRepo returns true when the adapter is configured and the task action category
// represents an optimization aimed at the live Macwell website repository.
func (a *Adapter) TargetsWebsiteRepo(actionCategory string) bool {
	if !a.IsConfigured() {
		return false
	}
	return websiteFacingCategories[strings.ToLower(strings.TrimSpace(actionCategory))]
}

// BuildCommandsForFramework returns the deterministic validation commands required before merging website PRs.
func BuildCommandsForFramework(framework string) []string {
	switch strings.ToLower(strings.TrimSpace(framework)) {
	case "", "nextjs-ts-pnpm", "nextjs":
		return []string{"pnpm install --frozen-lockfile", "pnpm lint", "pnpm build"}
	default:
		return []string{"npm ci", "npm run lint", "npm run build"}
	}
}

// Inspect checks repository access, branch HEAD, and known SEO files in the separate website repo.
func (a *Adapter) Inspect(ctx context.Context) Status {
	owner, repo, branch, prOnly := a.TargetSpec()
	framework := a.cfg.WebsiteRepoFramework
	if framework == "" {
		framework = "nextjs-ts-pnpm"
	}
	st := Status{
		Configured:         a.IsConfigured(),
		SetupState:         "setup_required",
		RepoOwner:          owner,
		RepoName:           repo,
		BaseBranch:         branch,
		Framework:          framework,
		PROnly:             prOnly,
		BuildCommands:      BuildCommandsForFramework(framework),
		DeploymentWorkflow: ".github/workflows/deploy.yml",
	}
	if !a.IsConfigured() {
		st.Summary = "Separate website repository integration requires WEBSITE_REPO_OWNER, WEBSITE_REPO_NAME, and WEBSITE_REPO_TOKEN."
		return st
	}

	repoSt := a.gh.InspectRepo(ctx, owner, repo, branch)
	st.Connected = repoSt.Connected
	st.Private = repoSt.Private
	st.HeadSHA = repoSt.HeadSHA
	st.Error = repoSt.Error
	if !repoSt.Connected || repoSt.Error != "" {
		st.SetupState = "error"
		if st.Error == "" {
			st.Error = "unable to verify repository connectivity"
		}
		st.Summary = "Website repository credentials configured, but repository inspection returned an error."
		return st
	}

	detected := make([]string, 0, len(KnownNextJSTSSEOFiles))
	for _, relPath := range KnownNextJSTSSEOFiles {
		if _, _, err := a.gh.GetFileContent(ctx, owner, repo, branch, relPath); err == nil {
			detected = append(detected, relPath)
		}
	}
	st.DetectedSEOFiles = detected
	st.SetupState = "connected"
	st.Summary = fmt.Sprintf("Connected to %s/%s (%s, PR-only=%t, %d/%d SEO paths detected).", owner, repo, framework, prOnly, len(detected), len(KnownNextJSTSSEOFiles))
	return st
}

// PrepareProposalChange packages a validated, non-destructive SEO proposal artifact targeting
// the separate website repository under PR review before any source code changes are merged.
func (a *Adapter) PrepareProposalChange(task db.AgentTaskRecord, site db.SiteRecord, affectedURLs []string, rawProposalJSON string) github.FileChange {
	owner, repo, branch, prOnly := a.TargetSpec()
	payload := map[string]any{
		"adapter":              "macwell-website-repo",
		"target_repository":    owner + "/" + repo,
		"base_branch":          branch,
		"framework":            a.cfg.WebsiteRepoFramework,
		"pr_only":              prOnly,
		"validation_commands":  BuildCommandsForFramework(a.cfg.WebsiteRepoFramework),
		"task_id":              task.ID,
		"site_domain":          site.Domain,
		"action_category":      task.ActionCategory,
		"title":                task.Title,
		"risk_level":           task.RiskLevel,
		"affected_urls":        affectedURLs,
		"candidate_seo_files":  KnownNextJSTSSEOFiles,
		"evidence":             task.Evidence,
		"recommendation":       task.Description,
		"rollback_plan":        task.RollbackPlan,
		"raw_proposal_payload": json.RawMessage(fallbackJSONObject(rawProposalJSON)),
		"generated_at":         time.Now().UTC().Format(time.RFC3339),
	}
	encoded, _ := json.MarshalIndent(payload, "", "  ")
	return github.FileChange{
		Path:    fmt.Sprintf("seo-agent/proposals/website-task-%d.json", task.ID),
		Content: string(encoded) + "\n",
	}
}

// EditsLiveOverrideFile returns true when the adapter is configured and the action category
// updates the shared live Next.js src/data/seo-overrides.json file.
func (a *Adapter) EditsLiveOverrideFile(actionCategory string) bool {
	if !a.IsConfigured() {
		return false
	}
	cat := strings.ToLower(strings.TrimSpace(actionCategory))
	return cat == "meta_title" || cat == "meta_description" || cat == "metadata_fix" ||
		cat == "content_factual_clarity" || cat == "heading_hierarchy" || cat == "competitor_content_gap"
}

// PrepareLiveSEOChanges reads existing src/data/seo-overrides.json from the target website repository,
// applies an evidence-backed optimization (using optional Author LLM when configured, with deterministic
// bounds checking), and returns both the live overrides file update and proposal audit artifact.
func (a *Adapter) PrepareLiveSEOChanges(
	ctx context.Context,
	task db.AgentTaskRecord,
	site db.SiteRecord,
	affectedURLs []string,
	rawProposalJSON string,
	llmClient *llm.Client,
) (changes []github.FileChange, authorModel string, reviewDiff string) {
	propChange := a.PrepareProposalChange(task, site, affectedURLs, rawProposalJSON)

	cat := strings.ToLower(strings.TrimSpace(task.ActionCategory))
	if !a.EditsLiveOverrideFile(cat) {
		return []github.FileChange{propChange}, "deterministic-planner", propChange.Content
	}

	owner, repo, branch, _ := a.TargetSpec()
	doc := SEOOverridesDocument{
		SchemaVersion: 1,
		Routes:        map[string]RouteOverride{},
	}
	if existingRaw, _, err := a.gh.GetFileContent(ctx, owner, repo, branch, OverridesFilePath); err == nil {
		var parsed SEOOverridesDocument
		if json.Unmarshal([]byte(existingRaw), &parsed) == nil {
			if parsed.SchemaVersion == 0 {
				parsed.SchemaVersion = 1
			}
			if parsed.Routes == nil {
				parsed.Routes = map[string]RouteOverride{}
			}
			doc = parsed
		}
	}

	routePath := normalizeRoutePath(affectedURLs)
	nowStr := time.Now().UTC().Format(time.RFC3339)
	entry := doc.Routes[routePath]
	entry.UpdatedByTask = task.ID
	entry.UpdatedAt = nowStr
	entry.EvidenceNote = truncatePlain(task.Evidence, 220)

	// Generate candidate title/description deterministically, optionally refined by Author LLM.
	titleCand, descCand := deterministicRouteSuggestion(routePath, task)
	authorModel = "deterministic-seo-engine"

	if llmClient != nil && llmClient.IsConfigured() {
		prompt := `Produce concise, factual SEO metadata JSON for a Macwell Technologies Next.js page. Never invent client counts, pricing, or fake claims. Output ONLY JSON {"title":"<=60 chars","description":"110-155 chars"}.`
		input := fmt.Sprintf("Route: %s\nTask: %s\nCategory: %s\nEvidence: %s\nSuggestion: %s",
			routePath, task.Title, task.ActionCategory, task.Evidence, task.Description)
		siteIDCopy := site.ID
		if res, err := llmClient.AnalyzeUntrustedSEOData(ctx, &siteIDCopy, "website_seo_draft", prompt, input); err == nil {
			authorModel = res.ModelUsed
			rawJSON := strings.TrimSpace(res.Content)
			rawJSON = strings.TrimPrefix(rawJSON, "```json")
			rawJSON = strings.TrimPrefix(rawJSON, "```")
			rawJSON = strings.TrimSuffix(rawJSON, "```")
			var aiMeta struct {
				Title       string `json:"title"`
				Description string `json:"description"`
			}
			if json.Unmarshal([]byte(strings.TrimSpace(rawJSON)), &aiMeta) == nil {
				if tLen := len([]rune(strings.TrimSpace(aiMeta.Title))); tLen >= 18 && tLen <= 70 {
					titleCand = strings.TrimSpace(aiMeta.Title)
				}
				if dLen := len([]rune(strings.TrimSpace(aiMeta.Description))); dLen >= 60 && dLen <= 165 {
					descCand = strings.TrimSpace(aiMeta.Description)
				}
			}
		}
	}

	if cat == "meta_title" || cat == "metadata_fix" || entry.Title == "" {
		entry.Title = titleCand
	}
	if cat == "meta_description" || cat == "metadata_fix" || cat == "content_factual_clarity" || cat == "competitor_content_gap" || entry.Description == "" {
		entry.Description = descCand
	}
	doc.UpdatedAt = nowStr
	doc.Routes[routePath] = entry

	ovBytes, _ := json.MarshalIndent(doc, "", "  ")
	ovContent := string(ovBytes) + "\n"
	ovChange := github.FileChange{Path: OverridesFilePath, Content: ovContent}
	return []github.FileChange{ovChange, propChange}, authorModel, ovContent
}

func normalizeRoutePath(urls []string) string {
	for _, raw := range urls {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.HasPrefix(raw, "/") {
			if raw == "/" {
				return "/"
			}
			return strings.TrimRight(raw, "/")
		}
		if u, err := url.Parse(raw); err == nil && u.Path != "" {
			if u.Path == "/" {
				return "/"
			}
			return strings.TrimRight(u.Path, "/")
		}
	}
	return "/"
}

func deterministicRouteSuggestion(routePath string, task db.AgentTaskRecord) (string, string) {
	label := strings.Trim(routePath, "/")
	if label == "" {
		label = "Custom Software & SaaS Engineering"
	} else {
		parts := strings.Split(label, "/")
		last := strings.ReplaceAll(parts[len(parts)-1], "-", " ")
		label = capitalizeWords(last)
	}
	title := truncatePlain(label+" | Macwell Technologies", 65)
	desc := strings.TrimSpace(task.Description)
	lowerDesc := strings.ToLower(desc)
	looksLikeInternalAdvice := len([]rune(desc)) < 65 ||
		strings.Contains(lowerDesc, "unique meta descriptions") ||
		strings.Contains(lowerDesc, "differentiate each") ||
		strings.Contains(lowerDesc, "ensure canonical") ||
		strings.Contains(lowerDesc, "consolidate duplicate") ||
		strings.Contains(lowerDesc, "intrinsic width")
	if looksLikeInternalAdvice {
		desc = "Macwell Technologies in Amreli, Gujarat delivers production-grade " + strings.ToLower(label) + ", custom software, web & mobile applications, CRM systems, and SaaS engineering."
	}
	return title, truncatePlain(desc, 158)
}

func capitalizeWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 0 {
			r := []rune(w)
			words[i] = strings.ToUpper(string(r[:1])) + string(r[1:])
		}
	}
	return strings.Join(words, " ")
}

func truncatePlain(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	rs := []rune(s)
	if len(rs) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(rs[:maxRunes]))
}

func fallbackJSONObject(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || (!strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[")) {
		return "{}"
	}
	if !json.Valid([]byte(trimmed)) {
		return "{}"
	}
	return trimmed
}
