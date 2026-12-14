package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
)

func TestGitHubDiffSecurityAndRepoAuthorization(t *testing.T) {
	cfg := config.Config{
		GitHubToken:      "test-token-do-not-leak",
		GitHubOwner:      "Macwell-Technologies",
		GitHubRepo:       "macwell-seo-platform",
		GitHubBaseBranch: "main",
		GitHubPROnly:     true,
	}
	cl := NewClient(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := cl.ValidateTargetRepo("personal-fork", "macwell-seo-platform"); !errors.Is(err, ErrRepoNotAuthorized) {
		t.Fatalf("expected ErrRepoNotAuthorized on personal fork, got %v", err)
	}
	if err := ScanChangesForSecretsAndScope([]FileChange{{Path: "deploy/nginx.conf", Content: "server {}"}}); !errors.Is(err, ErrDiffPolicyBlocked) {
		t.Fatalf("expected deploy/ edit to be blocked, got %v", err)
	}
	if err := ScanChangesForSecretsAndScope([]FileChange{{Path: "frontend/src/app/about/page.js", Content: "const k = 'ghp_1234567890abcdefghijklmnop'"}}); !errors.Is(err, ErrDiffPolicyBlocked) {
		t.Fatalf("expected secret in diff to be blocked, got %v", err)
	}
	if err := ScanChangesForSecretsAndScope([]FileChange{{Path: "content/services/crm.json", Content: `{"title":"CRM Development | Macwell Technologies"}`}}); err != nil {
		t.Fatalf("expected safe metadata update to pass diff check, got %v", err)
	}
}

func TestGitHubMockBranchCommitPRAndCheckRuns(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/Macwell-Technologies/macwell-seo-platform":
			_ = json.NewEncoder(w).Encode(map[string]any{"private": false, "fork": false, "default_branch": "main"})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/git/ref/heads/main"):
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "abc123base"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
			_ = json.NewEncoder(w).Encode(map[string]any{"ref": "refs/heads/seo-agent/fix-meta"})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/contents/"):
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/contents/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "def456commit"}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pulls"):
			_ = json.NewEncoder(w).Encode(map[string]any{"number": 42, "html_url": "https://github.com/Macwell-Technologies/macwell-seo-platform/pull/42", "state": "open"})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/check-runs"):
			_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 2, "check_runs": []map[string]string{
				{"name": "go-test", "status": "completed", "conclusion": "success"},
				{"name": "frontend", "status": "completed", "conclusion": "success"},
			}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := config.Config{
		GitHubToken:      "tok",
		GitHubOwner:      "Macwell-Technologies",
		GitHubRepo:       "macwell-seo-platform",
		GitHubBaseBranch: "main",
		GitHubAPIBaseURL: srv.URL,
		GitHubPROnly:     true,
	}
	cl := NewClient(cfg, nil)

	st := cl.InspectRepo(context.Background(), "", "", "")
	if !st.Connected || st.HeadSHA != "abc123base" {
		t.Fatalf("unexpected repo status: %+v", st)
	}

	pr, err := cl.ApplyBranchCommitAndPR(
		context.Background(), "Macwell-Technologies", "macwell-seo-platform", "main",
		"seo-agent/fix-meta", "fix(seo): clarify meta title", "fix(seo): clarify meta title", "Evidence-backed",
		[]FileChange{{Path: "seo/metadata/home.json", Content: `{"title":"Macwell Technologies"}`}},
	)
	if err != nil || pr.Number != 42 || pr.HeadSHA != "def456commit" {
		t.Fatalf("ApplyBranchCommitAndPR failed: %+v err=%v", pr, err)
	}

	ci, err := cl.GetCommitCIStatus(context.Background(), "Macwell-Technologies", "macwell-seo-platform", pr.HeadSHA)
	if err != nil || ci.Status != "success" || ci.TotalCount != 2 {
		t.Fatalf("GetCommitCIStatus failed: %+v err=%v", ci, err)
	}
}

func TestGitHubSeparateWebsiteRepoIsolationAndGetFileContent(t *testing.T) {
	var seenWebsiteAuth, seenPlatformAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell":
			seenWebsiteAuth = r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(map[string]any{"private": true, "fork": false, "default_branch": "main"})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "websha123"}})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/contents/src/config/seo.ts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"type":     "file",
				"encoding": "base64",
				"sha":      "blobsha1",
				"content":  base64.StdEncoding.EncodeToString([]byte("export const siteSEO = {};\n")),
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/Macwell-Technologies/macwell-seo-platform":
			seenPlatformAuth = r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(map[string]any{"private": false, "fork": false, "default_branch": "main"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := config.Config{
		GitHubToken:          "platform-token",
		GitHubOwner:          "Macwell-Technologies",
		GitHubRepo:           "macwell-seo-platform",
		GitHubBaseBranch:     "main",
		GitHubAPIBaseURL:     srv.URL,
		GitHubPROnly:         true,
		WebsiteRepoOwner:     "savangajera7",
		WebsiteRepoName:      "macwell",
		WebsiteRepoBranch:    "main",
		WebsiteRepoToken:     "website-token",
		WebsiteRepoFramework: "nextjs-ts-pnpm",
		WebsitePROnly:        true,
	}
	cl := NewClient(cfg, nil)

	if !cl.IsWebsiteRepoConfigured() {
		t.Fatal("expected website repo configured")
	}
	if err := cl.ValidateTargetRepo("savangajera7", "macwell"); err != nil {
		t.Fatalf("expected authorized website repo, got %v", err)
	}
	if err := cl.ValidateTargetRepo("savangajera7", "other-repo"); !errors.Is(err, ErrRepoNotAuthorized) {
		t.Fatalf("expected unauthorized other repo to fail, got %v", err)
	}

	st := cl.InspectRepo(context.Background(), "savangajera7", "macwell", "main")
	if !st.Connected || st.HeadSHA != "websha123" || !st.PROnly {
		t.Fatalf("unexpected website repo inspect result: %+v", st)
	}
	_ = cl.InspectRepo(context.Background(), "Macwell-Technologies", "macwell-seo-platform", "main")
	if seenWebsiteAuth != "Bearer website-token" || seenPlatformAuth != "Bearer platform-token" {
		t.Fatalf("unexpected token isolation: web=%q platform=%q", seenWebsiteAuth, seenPlatformAuth)
	}

	content, sha, err := cl.GetFileContent(context.Background(), "savangajera7", "macwell", "main", "src/config/seo.ts")
	if err != nil || sha != "blobsha1" || !strings.Contains(content, "siteSEO") {
		t.Fatalf("GetFileContent failed: content=%q sha=%q err=%v", content, sha, err)
	}
}

func TestMergePullRequestRequiresPassingCI(t *testing.T) {
	ciState := "failure"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/pulls/12":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"state": "open",
				"head":  map[string]string{"sha": "headsha999"},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/commits/headsha999/check-runs":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"check_runs":  []map[string]string{{"name": "build", "status": "completed", "conclusion": ciState}},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/repos/savangajera7/macwell/pulls/12/merge":
			_ = json.NewEncoder(w).Encode(map[string]any{"merged": true, "sha": "mergedsha123"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := config.Config{
		GitHubAPIBaseURL:  srv.URL,
		WebsiteRepoOwner:  "savangajera7",
		WebsiteRepoName:   "macwell",
		WebsiteRepoBranch: "main",
		WebsiteRepoToken:  "web-tok",
	}
	cl := NewClient(cfg, nil)

	if _, err := cl.MergePullRequest(context.Background(), "savangajera7", "macwell", 12, "seo: auto-merge"); err == nil {
		t.Fatal("expected failed CI to block PR auto-merge")
	}

	ciState = "success"
	mergeSHA, err := cl.MergePullRequest(context.Background(), "savangajera7", "macwell", 12, "seo: auto-merge")
	if err != nil || mergeSHA != "mergedsha123" {
		t.Fatalf("expected clean merge after passing CI, got sha=%q err=%v", mergeSHA, err)
	}
}

func TestGetCommitCIStatusFallsBackToActionsRunsOnFineGrainedPAT403(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/commits/sha403/check-runs":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible by personal access token"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/actions/runs":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"workflow_runs": []map[string]string{
					{"name": "Verify, Build & Deploy", "status": "completed", "conclusion": "success"},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/repos/savangajera7/macwell/pulls/7":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"state":            "closed",
				"merged":           true,
				"merge_commit_sha": "merged777",
				"head":             map[string]string{"sha": "sha403"},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cl := NewClient(config.Config{
		GitHubAPIBaseURL:  srv.URL,
		WebsiteRepoOwner:  "savangajera7",
		WebsiteRepoName:   "macwell",
		WebsiteRepoBranch: "main",
		WebsiteRepoToken:  "fine-grained-pat",
	}, nil)

	ci, err := cl.GetCommitCIStatus(context.Background(), "savangajera7", "macwell", "sha403")
	if err != nil || ci.Status != "success" || ci.TotalCount != 1 {
		t.Fatalf("expected Actions fallback to succeed, got %+v err=%v", ci, err)
	}

	prState, err := cl.GetPullRequestState(context.Background(), "savangajera7", "macwell", 7)
	if err != nil || !prState.Merged || prState.MergeCommitSHA != "merged777" {
		t.Fatalf("unexpected GetPullRequestState: %+v err=%v", prState, err)
	}
}

func TestGetCommitCIStatusDistinguishesCancelledWorkflowFromFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/check-runs"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Resource not accessible by personal access token"}`))
		case strings.Contains(r.URL.Path, "/actions/runs"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"total_count": 1,
				"workflow_runs": []map[string]string{
					{"name": "Verify, Build & Deploy", "status": "completed", "conclusion": "cancelled"},
				},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cl := NewClient(config.Config{
		GitHubAPIBaseURL:  srv.URL,
		WebsiteRepoOwner:  "savangajera7",
		WebsiteRepoName:   "macwell",
		WebsiteRepoBranch: "main",
		WebsiteRepoToken:  "fine-grained-pat",
	}, nil)

	ci, err := cl.GetCommitCIStatus(context.Background(), "savangajera7", "macwell", "shacancelled")
	if err != nil || ci.Status != "cancelled" {
		t.Fatalf("expected cancelled CI status, got %+v err=%v", ci, err)
	}
}
