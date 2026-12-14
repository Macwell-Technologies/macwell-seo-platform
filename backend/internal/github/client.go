package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
)

const maxGHResponseBytes = 2 << 20

var (
	// ErrNotConfigured indicates GITHUB_TOKEN or repo metadata is missing.
	ErrNotConfigured = errors.New("github integration is not configured (set GITHUB_TOKEN, GITHUB_OWNER, GITHUB_REPO)")
	// ErrRepoNotAuthorized indicates an attempt to target an unauthorized repository or fork.
	ErrRepoNotAuthorized = errors.New("github operation blocked: repository does not match authorized organization repo")
	// ErrDiffPolicyBlocked indicates proposed diff touches forbidden infra paths or secret patterns.
	ErrDiffPolicyBlocked = errors.New("github change blocked by diff security policy")
)

var secretScanPatterns = []*regexp.Regexp{
	regexp.MustCompile(`AIza[0-9A-Za-z\-_]{20,}`),
	regexp.MustCompile(`ghp_[0-9A-Za-z]{20,}`),
	regexp.MustCompile(`github_pat_[0-9A-Za-z_]{20,}`),
	regexp.MustCompile(`-----BEGIN\s+[A-Z ]*PRIVATE KEY-----`),
	regexp.MustCompile(`GOCSPX-[0-9A-Za-z\-_]{10,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9]{20,}`),
}

var forbiddenPathPrefixes = []string{
	".env",
	".github/",
	"deploy/",
	"backend/migrations/",
	"backend/internal/auth/",
	"backend/internal/crypto/",
	"backend/internal/agent/policy/",
}

// RepoStatus summarizes connection & base branch verification without returning secrets.
type RepoStatus struct {
	Configured      bool   `json:"configured"`
	AuthorizedOwner string `json:"authorized_owner"`
	AuthorizedRepo  string `json:"authorized_repo"`
	BaseBranch      string `json:"base_branch"`
	PROnly          bool   `json:"pr_only"`
	Connected       bool   `json:"connected"`
	Private         bool   `json:"private"`
	DefaultBranch   string `json:"default_branch,omitempty"`
	PRRequired      bool   `json:"pr_required"`
	HeadSHA         string `json:"head_sha,omitempty"`
	Error           string `json:"error,omitempty"`
}

// PullRequestResult captures created PR metadata.
type PullRequestResult struct {
	Number  uint32 `json:"number"`
	HTMLURL string `json:"html_url"`
	HeadSHA string `json:"head_sha"`
	State   string `json:"state"`
}

// CIStatusResult aggregates GitHub check-runs for a commit SHA.
type CIStatusResult struct {
	Status     string `json:"status"` // pending|running|success|failure|unknown
	TotalCount int    `json:"total_count"`
	Summary    string `json:"summary"`
}

// DeploymentResult summarizes recent GitHub deployment statuses.
type DeploymentResult struct {
	Found       bool   `json:"found"`
	State       string `json:"state"`
	Environment string `json:"environment,omitempty"`
	Ref         string `json:"ref,omitempty"`
	Description string `json:"description,omitempty"`
}

// FileChange describes a validated file update on an isolated branch.
type FileChange struct {
	Path    string
	Content string
}

// Client interacts exclusively with the configured organization GitHub repository REST API.
type Client struct {
	cfg        config.Config
	log        *slog.Logger
	httpClient *http.Client
}

// NewClient constructs a GitHub API adapter scoped strictly to cfg.GitHubOwner/cfg.GitHubRepo.
func NewClient(cfg config.Config, log *slog.Logger) *Client {
	return &Client{
		cfg:        cfg,
		log:        log,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

// IsConfigured reports whether GITHUB_TOKEN, owner, and repo are set.
func (c *Client) IsConfigured() bool {
	return c != nil && c.cfg.GitHubConfigured()
}

// IsWebsiteRepoConfigured reports whether a separate authorized website repository is configured.
func (c *Client) IsWebsiteRepoConfigured() bool {
	return c != nil && c.cfg.WebsiteRepoConfigured()
}

// ValidateTargetRepo prevents writing to personal forks or arbitrary external repositories.
// Only the platform repository (GITHUB_OWNER/GITHUB_REPO) and explicitly configured
// separate website repository (WEBSITE_REPO_OWNER/WEBSITE_REPO_NAME) are permitted.
func (c *Client) ValidateTargetRepo(owner, repo string) error {
	o := strings.TrimSpace(owner)
	r := strings.TrimSpace(repo)
	if o == "" || r == "" {
		return ErrRepoNotAuthorized
	}
	if strings.EqualFold(o, strings.TrimSpace(c.cfg.GitHubOwner)) &&
		strings.EqualFold(r, strings.TrimSpace(c.cfg.GitHubRepo)) {
		return nil
	}
	if c.cfg.WebsiteRepoOwner != "" && c.cfg.WebsiteRepoName != "" &&
		strings.EqualFold(o, strings.TrimSpace(c.cfg.WebsiteRepoOwner)) &&
		strings.EqualFold(r, strings.TrimSpace(c.cfg.WebsiteRepoName)) {
		return nil
	}
	return ErrRepoNotAuthorized
}

func (c *Client) tokenForRepo(owner, repo string) (string, error) {
	if c == nil {
		return "", ErrNotConfigured
	}
	if err := c.ValidateTargetRepo(owner, repo); err != nil {
		return "", err
	}
	o := strings.TrimSpace(owner)
	r := strings.TrimSpace(repo)
	if strings.EqualFold(o, strings.TrimSpace(c.cfg.GitHubOwner)) &&
		strings.EqualFold(r, strings.TrimSpace(c.cfg.GitHubRepo)) {
		if strings.TrimSpace(c.cfg.GitHubToken) == "" {
			return "", ErrNotConfigured
		}
		return c.cfg.GitHubToken, nil
	}
	if strings.TrimSpace(c.cfg.WebsiteRepoToken) != "" {
		return c.cfg.WebsiteRepoToken, nil
	}
	if strings.EqualFold(o, strings.TrimSpace(c.cfg.GitHubOwner)) && strings.TrimSpace(c.cfg.GitHubToken) != "" {
		return c.cfg.GitHubToken, nil
	}
	return "", ErrNotConfigured
}

func escapeRepoPath(cleanPath string) string {
	parts := strings.Split(cleanPath, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// ScanChangesForSecretsAndScope blocks commits touching sensitive security/deploy files or leaking credentials.
func ScanChangesForSecretsAndScope(changes []FileChange) error {
	if len(changes) == 0 {
		return fmt.Errorf("%w: no file changes supplied", ErrDiffPolicyBlocked)
	}
	for _, ch := range changes {
		normPath := strings.TrimPrefix(strings.TrimSpace(ch.Path), "./")
		if normPath == "" || strings.Contains(normPath, "..") || strings.HasPrefix(normPath, "/") {
			return fmt.Errorf("%w: invalid file path %q", ErrDiffPolicyBlocked, ch.Path)
		}
		for _, bad := range forbiddenPathPrefixes {
			if strings.HasPrefix(normPath, bad) || normPath == ".env" || strings.HasSuffix(normPath, ".key") || strings.HasSuffix(normPath, ".pem") {
				return fmt.Errorf("%w: autonomous changes cannot modify protected path %q", ErrDiffPolicyBlocked, normPath)
			}
		}
		for _, re := range secretScanPatterns {
			if re.MatchString(ch.Content) {
				return fmt.Errorf("%w: potential credential pattern detected in %q", ErrDiffPolicyBlocked, normPath)
			}
		}
	}
	return nil
}

// InspectRepo verifies repository access, base branch HEAD, and PR protection posture.
func (c *Client) InspectRepo(ctx context.Context, owner, repo, baseBranch string) RepoStatus {
	if owner == "" {
		owner = c.cfg.GitHubOwner
	}
	if repo == "" {
		repo = c.cfg.GitHubRepo
	}
	isWebsiteTarget := c != nil && c.cfg.WebsiteRepoOwner != "" && c.cfg.WebsiteRepoName != "" &&
		strings.EqualFold(strings.TrimSpace(owner), strings.TrimSpace(c.cfg.WebsiteRepoOwner)) &&
		strings.EqualFold(strings.TrimSpace(repo), strings.TrimSpace(c.cfg.WebsiteRepoName))
	if baseBranch == "" {
		if isWebsiteTarget && c.cfg.WebsiteRepoBranch != "" {
			baseBranch = c.cfg.WebsiteRepoBranch
		} else {
			baseBranch = c.cfg.GitHubBaseBranch
		}
	}
	prOnly := c.cfg.GitHubPROnly
	if isWebsiteTarget {
		prOnly = c.cfg.WebsitePROnly
	}
	st := RepoStatus{
		Configured:      false,
		AuthorizedOwner: owner,
		AuthorizedRepo:  repo,
		BaseBranch:      baseBranch,
		PROnly:          prOnly,
		PRRequired:      prOnly,
	}
	token, tokErr := c.tokenForRepo(owner, repo)
	if tokErr != nil {
		if !errors.Is(tokErr, ErrNotConfigured) {
			st.Error = tokErr.Error()
		}
		return st
	}
	st.Configured = true

	var repoMeta struct {
		Private       bool   `json:"private"`
		Fork          bool   `json:"fork"`
		DefaultBranch string `json:"default_branch"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s", url.PathEscape(owner), url.PathEscape(repo)), nil, &repoMeta); err != nil {
		st.Error = "unable to inspect repository metadata"
		return st
	}
	if repoMeta.Fork {
		st.Error = "target repository is flagged as a fork; refusing autonomous writes to forks"
		return st
	}
	st.Connected = true
	st.Private = repoMeta.Private
	st.DefaultBranch = repoMeta.DefaultBranch

	var refMeta struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/git/ref/heads/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(baseBranch)), nil, &refMeta); err == nil {
		st.HeadSHA = refMeta.Object.SHA
	}
	return st
}

// GetFileContent reads a UTF-8 file and its blob SHA from an authorized GitHub repository.
func (c *Client) GetFileContent(ctx context.Context, owner, repo, branch, filePath string) (string, string, error) {
	token, err := c.tokenForRepo(owner, repo)
	if err != nil {
		return "", "", err
	}
	cleanPath := strings.TrimPrefix(strings.TrimSpace(filePath), "./")
	if cleanPath == "" || strings.Contains(cleanPath, "..") || strings.HasPrefix(cleanPath, "/") {
		return "", "", fmt.Errorf("%w: invalid file path %q", ErrDiffPolicyBlocked, filePath)
	}
	endpoint := fmt.Sprintf("/repos/%s/%s/contents/%s", url.PathEscape(owner), url.PathEscape(repo), escapeRepoPath(cleanPath))
	if strings.TrimSpace(branch) != "" {
		endpoint += "?ref=" + url.QueryEscape(branch)
	}
	var out struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
		SHA      string `json:"sha"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodGet, endpoint, nil, &out); err != nil {
		return "", "", err
	}
	if out.Type != "" && out.Type != "file" {
		return "", out.SHA, fmt.Errorf("expected file, got %q", out.Type)
	}
	if strings.EqualFold(out.Encoding, "base64") {
		cleaned := strings.ReplaceAll(out.Content, "\n", "")
		decoded, decErr := base64.StdEncoding.DecodeString(cleaned)
		if decErr != nil {
			return "", "", fmt.Errorf("decode repository file: %w", decErr)
		}
		return string(decoded), out.SHA, nil
	}
	return out.Content, out.SHA, nil
}

// ApplyBranchCommitAndPR creates an isolated branch from baseBranch (never force-pushing),
// commits scanned FileChanges, and opens a pull request against baseBranch.
func (c *Client) ApplyBranchCommitAndPR(
	ctx context.Context,
	owner, repo, baseBranch, newBranch, commitMsg, prTitle, prBody string,
	changes []FileChange,
) (PullRequestResult, error) {
	token, err := c.tokenForRepo(owner, repo)
	if err != nil {
		return PullRequestResult{}, err
	}
	if err := ScanChangesForSecretsAndScope(changes); err != nil {
		return PullRequestResult{}, err
	}
	if newBranch == "" || strings.EqualFold(newBranch, baseBranch) || strings.EqualFold(newBranch, "main") || strings.EqualFold(newBranch, "master") {
		return PullRequestResult{}, errors.New("refusing direct push to base/protected branch; isolated branch required")
	}

	// 1. Resolve base branch HEAD SHA
	var baseRef struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/git/ref/heads/%s", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(baseBranch)), nil, &baseRef); err != nil {
		return PullRequestResult{}, fmt.Errorf("lookup base branch %s: %w", baseBranch, err)
	}

	// 2. Create isolated branch (non-force)
	if err := c.doJSONWithToken(ctx, token, http.MethodPost, fmt.Sprintf("/repos/%s/%s/git/refs", url.PathEscape(owner), url.PathEscape(repo)), map[string]any{
		"ref": "refs/heads/" + newBranch,
		"sha": baseRef.Object.SHA,
	}, nil); err != nil {
		return PullRequestResult{}, fmt.Errorf("create isolated branch: %w", err)
	}

	// 3. Commit each validated file change onto the isolated branch via Contents API.
	lastCommitSHA := baseRef.Object.SHA
	for _, ch := range changes {
		cleanPath := strings.TrimPrefix(strings.TrimSpace(ch.Path), "./")
		existingSHA := ""
		var curFile struct {
			SHA string `json:"sha"`
		}
		if err := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/contents/%s?ref=%s", url.PathEscape(owner), url.PathEscape(repo), escapeRepoPath(cleanPath), url.QueryEscape(newBranch)), nil, &curFile); err == nil {
			existingSHA = curFile.SHA
		}

		putBody := map[string]any{
			"message": commitMsg,
			"content": base64.StdEncoding.EncodeToString([]byte(ch.Content)),
			"branch":  newBranch,
		}
		if existingSHA != "" {
			putBody["sha"] = existingSHA
		}
		var putResp struct {
			Commit struct {
				SHA string `json:"sha"`
			} `json:"commit"`
		}
		if err := c.doJSONWithToken(ctx, token, http.MethodPut, fmt.Sprintf("/repos/%s/%s/contents/%s", url.PathEscape(owner), url.PathEscape(repo), escapeRepoPath(cleanPath)), putBody, &putResp); err != nil {
			return PullRequestResult{}, fmt.Errorf("commit %s: %w", cleanPath, err)
		}
		if putResp.Commit.SHA != "" {
			lastCommitSHA = putResp.Commit.SHA
		}
	}

	// 4. Open Pull Request against baseBranch (no bypass of required checks).
	var prResp struct {
		Number  uint32 `json:"number"`
		HTMLURL string `json:"html_url"`
		State   string `json:"state"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodPost, fmt.Sprintf("/repos/%s/%s/pulls", url.PathEscape(owner), url.PathEscape(repo)), map[string]any{
		"title": prTitle,
		"head":  newBranch,
		"base":  baseBranch,
		"body":  prBody,
	}, &prResp); err != nil {
		return PullRequestResult{}, fmt.Errorf("create pull request: %w", err)
	}

	return PullRequestResult{
		Number:  prResp.Number,
		HTMLURL: prResp.HTMLURL,
		HeadSHA: lastCommitSHA,
		State:   prResp.State,
	}, nil
}

// PullRequestState captures live merge and open/closed state for a pull request.
type PullRequestState struct {
	State          string `json:"state"`
	Merged         bool   `json:"merged"`
	MergeCommitSHA string `json:"merge_commit_sha,omitempty"`
	HeadSHA        string `json:"head_sha,omitempty"`
}

// GetPullRequestState reads current open/merged/closed metadata for an existing PR.
func (c *Client) GetPullRequestState(ctx context.Context, owner, repo string, prNumber uint32) (PullRequestState, error) {
	if prNumber == 0 {
		return PullRequestState{}, errors.New("pull request number must be positive")
	}
	token, err := c.tokenForRepo(owner, repo)
	if err != nil {
		return PullRequestState{}, err
	}
	var pr struct {
		State          string `json:"state"`
		Merged         bool   `json:"merged"`
		MergeCommitSHA string `json:"merge_commit_sha"`
		Head           struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/pulls/%d", url.PathEscape(owner), url.PathEscape(repo), prNumber), nil, &pr); err != nil {
		return PullRequestState{}, err
	}
	return PullRequestState{
		State:          pr.State,
		Merged:         pr.Merged,
		MergeCommitSHA: pr.MergeCommitSHA,
		HeadSHA:        pr.Head.SHA,
	}, nil
}

// GetCommitCIStatus queries GitHub check-runs, falling back to Actions workflow runs
// and classic commit statuses when fine-grained PATs lack Checks API access.
func (c *Client) GetCommitCIStatus(ctx context.Context, owner, repo, sha string) (CIStatusResult, error) {
	token, err := c.tokenForRepo(owner, repo)
	if err != nil {
		return CIStatusResult{Status: "unknown", Summary: err.Error()}, err
	}
	var out struct {
		TotalCount int `json:"total_count"`
		CheckRuns  []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	checkErr := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/commits/%s/check-runs", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(sha)), nil, &out)
	if checkErr == nil && out.TotalCount > 0 {
		running := 0
		failed := 0
		cancelled := 0
		for _, cr := range out.CheckRuns {
			if cr.Status != "completed" {
				running++
				continue
			}
			switch cr.Conclusion {
			case "success", "neutral", "skipped":
			case "cancelled":
				cancelled++
			default:
				failed++
			}
		}
		if failed > 0 {
			return CIStatusResult{Status: "failure", TotalCount: out.TotalCount, Summary: fmt.Sprintf("%d/%d check run(s) failed", failed, out.TotalCount)}, nil
		}
		if running > 0 {
			return CIStatusResult{Status: "running", TotalCount: out.TotalCount, Summary: fmt.Sprintf("%d check run(s) still running", running)}, nil
		}
		if cancelled > 0 {
			return CIStatusResult{Status: "cancelled", TotalCount: out.TotalCount, Summary: fmt.Sprintf("%d/%d check run(s) cancelled", cancelled, out.TotalCount)}, nil
		}
		return CIStatusResult{Status: "success", TotalCount: out.TotalCount, Summary: fmt.Sprintf("All %d check run(s) passed", out.TotalCount)}, nil
	}

	// Fallback 1: GitHub Actions workflow_runs endpoint (supported cleanly by Fine-Grained PAT "Actions: Read-only").
	var wfOut struct {
		TotalCount   int `json:"total_count"`
		WorkflowRuns []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"workflow_runs"`
	}
	if wfErr := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/actions/runs?head_sha=%s", url.PathEscape(owner), url.PathEscape(repo), url.QueryEscape(sha)), nil, &wfOut); wfErr == nil {
		if wfOut.TotalCount > 0 && len(wfOut.WorkflowRuns) > 0 {
			running := 0
			failed := 0
			cancelled := 0
			for _, wr := range wfOut.WorkflowRuns {
				if wr.Status != "completed" {
					running++
					continue
				}
				switch wr.Conclusion {
				case "success", "neutral", "skipped":
				case "cancelled":
					cancelled++
				default:
					failed++
				}
			}
			if failed > 0 {
				return CIStatusResult{Status: "failure", TotalCount: len(wfOut.WorkflowRuns), Summary: fmt.Sprintf("%d/%d workflow run(s) failed", failed, len(wfOut.WorkflowRuns))}, nil
			}
			if running > 0 {
				return CIStatusResult{Status: "running", TotalCount: len(wfOut.WorkflowRuns), Summary: fmt.Sprintf("%d workflow run(s) still running", running)}, nil
			}
			if cancelled > 0 {
				return CIStatusResult{Status: "cancelled", TotalCount: len(wfOut.WorkflowRuns), Summary: fmt.Sprintf("%d/%d workflow run(s) cancelled", cancelled, len(wfOut.WorkflowRuns))}, nil
			}
			return CIStatusResult{Status: "success", TotalCount: len(wfOut.WorkflowRuns), Summary: fmt.Sprintf("All %d workflow run(s) passed", len(wfOut.WorkflowRuns))}, nil
		}
		if checkErr == nil {
			return CIStatusResult{Status: "pending", TotalCount: 0, Summary: "No check or workflow runs reported yet"}, nil
		}
	}

	// Fallback 2: Classic combined commit status (supported by "Commit statuses: Read-only").
	var stOut struct {
		State      string `json:"state"`
		TotalCount int    `json:"total_count"`
	}
	if stErr := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/commits/%s/status", url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(sha)), nil, &stOut); stErr == nil && stOut.TotalCount > 0 {
		switch stOut.State {
		case "success":
			return CIStatusResult{Status: "success", TotalCount: stOut.TotalCount, Summary: fmt.Sprintf("%d commit status check(s) passed", stOut.TotalCount)}, nil
		case "failure", "error":
			return CIStatusResult{Status: "failure", TotalCount: stOut.TotalCount, Summary: "Commit status check failed"}, nil
		default:
			return CIStatusResult{Status: "pending", TotalCount: stOut.TotalCount, Summary: "Commit status check pending"}, nil
		}
	}

	if checkErr != nil {
		return CIStatusResult{Status: "unknown", Summary: checkErr.Error()}, checkErr
	}
	return CIStatusResult{Status: "pending", TotalCount: 0, Summary: "No check runs reported yet"}, nil
}

// MergePullRequest squashes an open pull request into its base branch strictly after
// confirming all GitHub CI check-runs have passed cleanly for its current head SHA.
func (c *Client) MergePullRequest(ctx context.Context, owner, repo string, prNumber uint32, commitTitle string) (string, error) {
	if prNumber == 0 {
		return "", errors.New("pull request number must be positive")
	}
	token, err := c.tokenForRepo(owner, repo)
	if err != nil {
		return "", err
	}
	var prMeta struct {
		State string `json:"state"`
		Head  struct {
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/pulls/%d", url.PathEscape(owner), url.PathEscape(repo), prNumber), nil, &prMeta); err != nil {
		return "", fmt.Errorf("inspect pull request #%d: %w", prNumber, err)
	}
	if !strings.EqualFold(prMeta.State, "open") {
		return "", fmt.Errorf("pull request #%d is %s, not open", prNumber, prMeta.State)
	}
	if strings.TrimSpace(prMeta.Head.SHA) == "" {
		return "", fmt.Errorf("pull request #%d missing head SHA", prNumber)
	}

	ci, err := c.GetCommitCIStatus(ctx, owner, repo, prMeta.Head.SHA)
	if err != nil {
		return "", fmt.Errorf("verify CI status before merge: %w", err)
	}
	if ci.TotalCount == 0 || ci.Status != "success" {
		return "", fmt.Errorf("refusing auto-merge for PR #%d: CI status=%s (%s)", prNumber, ci.Status, ci.Summary)
	}

	var mergeResp struct {
		Merged bool   `json:"merged"`
		SHA    string `json:"sha"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodPut, fmt.Sprintf("/repos/%s/%s/pulls/%d/merge", url.PathEscape(owner), url.PathEscape(repo), prNumber), map[string]any{
		"commit_title": commitTitle,
		"sha":          prMeta.Head.SHA,
		"merge_method": "squash",
	}, &mergeResp); err != nil {
		return "", fmt.Errorf("merge pull request #%d: %w", prNumber, err)
	}
	if !mergeResp.Merged {
		return "", fmt.Errorf("github declined merge for PR #%d", prNumber)
	}
	return mergeResp.SHA, nil
}

// GetLatestDeployment inspects the latest GitHub Deployment and its newest status.
func (c *Client) GetLatestDeployment(ctx context.Context, owner, repo string) (DeploymentResult, error) {
	token, err := c.tokenForRepo(owner, repo)
	if err != nil {
		return DeploymentResult{}, err
	}
	var deps []struct {
		ID          uint64 `json:"id"`
		Environment string `json:"environment"`
		Ref         string `json:"ref"`
	}
	if err := c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/deployments?per_page=1", url.PathEscape(owner), url.PathEscape(repo)), nil, &deps); err != nil {
		return DeploymentResult{}, err
	}
	if len(deps) == 0 {
		return DeploymentResult{Found: false}, nil
	}
	var statuses []struct {
		State       string `json:"state"`
		Description string `json:"description"`
	}
	_ = c.doJSONWithToken(ctx, token, http.MethodGet, fmt.Sprintf("/repos/%s/%s/deployments/%d/statuses?per_page=1", url.PathEscape(owner), url.PathEscape(repo), deps[0].ID), nil, &statuses)
	state := "pending"
	desc := ""
	if len(statuses) > 0 {
		state = statuses[0].State
		desc = statuses[0].Description
	}
	return DeploymentResult{
		Found:       true,
		State:       state,
		Environment: deps[0].Environment,
		Ref:         deps[0].Ref,
		Description: desc,
	}, nil
}

func (c *Client) doJSONWithToken(ctx context.Context, token, method, path string, reqPayload any, out any) error {
	base, err := url.Parse(c.cfg.GitHubAPIBaseURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return errors.New("invalid GITHUB_API_BASE_URL")
	}
	var body io.Reader
	if reqPayload != nil {
		raw, mErr := json.Marshal(reqPayload)
		if mErr != nil {
			return mErr
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base.String(), "/")+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if reqPayload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req) // #nosec G107 -- endpoint derived from GITHUB_API_BASE_URL
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxGHResponseBytes))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("github api HTTP %d", resp.StatusCode)
	}
	if out != nil && len(rawResp) > 0 {
		return json.Unmarshal(rawResp, out)
	}
	return nil
}
