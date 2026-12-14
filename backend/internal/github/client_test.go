package github

import (
	"context"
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
