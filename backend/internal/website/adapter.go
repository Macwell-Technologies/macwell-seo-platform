package website

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/github"
)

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
	"meta_title":          true,
	"meta_description":    true,
	"image_alt":           true,
	"internal_link":       true,
	"structured_data":     true,
	"canonical_update":    true,
	"redirect_change":     true,
	"content_improvement": true,
	"sitemap_update":      true,
	"heading_hierarchy":   true,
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
