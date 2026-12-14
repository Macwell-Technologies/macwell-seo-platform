package website

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/github"
)

func TestAdapterSetupRequiredByDefault(t *testing.T) {
	cfg := config.Config{
		GitHubOwner:          "Macwell-Technologies",
		GitHubRepo:           "macwell-seo-platform",
		WebsiteRepoFramework: "nextjs-ts-pnpm",
		WebsitePROnly:        true,
	}
	ad := NewAdapter(cfg, github.NewClient(cfg, nil))
	if ad.IsConfigured() {
		t.Fatal("expected unconfigured adapter when WEBSITE_REPO_* missing")
	}
	st := ad.Inspect(context.Background())
	if st.SetupState != "setup_required" || !st.PROnly || len(st.BuildCommands) == 0 {
		t.Fatalf("unexpected setup_required status: %+v", st)
	}
	if ad.TargetsWebsiteRepo("meta_description") {
		t.Fatal("should not route website task when adapter is unconfigured")
	}
}

func TestAdapterInspectsSeparateWebsiteRepoAndBuildsProposal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/savangajera7/macwell":
			_ = json.NewEncoder(w).Encode(map[string]any{"private": true, "fork": false, "default_branch": "main"})
		case "/repos/savangajera7/macwell/git/ref/heads/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "webhead1"}})
		case "/repos/savangajera7/macwell/contents/package.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "base64", "sha": "s1", "content": base64.StdEncoding.EncodeToString([]byte(`{"name":"macwell-website"}`))})
		case "/repos/savangajera7/macwell/contents/src/config/seo.ts":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "base64", "sha": "s2", "content": base64.StdEncoding.EncodeToString([]byte(`export const siteSEO = {};`))})
		case "/repos/savangajera7/macwell/contents/src/app/sitemap.ts":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "base64", "sha": "s3", "content": base64.StdEncoding.EncodeToString([]byte(`export default function sitemap() {}`))})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := config.Config{
		GitHubOwner:          "Macwell-Technologies",
		GitHubRepo:           "macwell-seo-platform",
		GitHubAPIBaseURL:     srv.URL,
		WebsiteRepoOwner:     "savangajera7",
		WebsiteRepoName:      "macwell",
		WebsiteRepoBranch:    "main",
		WebsiteRepoToken:     "web-secret-token",
		WebsiteRepoFramework: "nextjs-ts-pnpm",
		WebsitePROnly:        true,
	}
	ad := NewAdapter(cfg, github.NewClient(cfg, nil))
	st := ad.Inspect(context.Background())
	if !st.Connected || st.SetupState != "connected" || len(st.DetectedSEOFiles) != 3 {
		t.Fatalf("unexpected connected website repo status: %+v", st)
	}
	if !ad.TargetsWebsiteRepo("meta_title") {
		t.Fatal("expected website-facing task to target website adapter")
	}

	ch := ad.PrepareProposalChange(
		db.AgentTaskRecord{ID: 77, ActionCategory: "meta_title", Title: "Clarify homepage title", RiskLevel: "low"},
		db.SiteRecord{Domain: "macwelltechnologies.com"},
		[]string{"https://macwelltechnologies.com/"},
		`{"title":"Macwell Technologies"}`,
	)
	if ch.Path != "seo-agent/proposals/website-task-77.json" || !strings.Contains(ch.Content, "savangajera7/macwell") {
		t.Fatalf("unexpected proposal artifact: %+v", ch)
	}

	changes, _, diff := ad.PrepareLiveSEOChanges(
		context.Background(),
		db.AgentTaskRecord{ID: 88, ActionCategory: "meta_description", Title: "Clarify CRM meta description", Evidence: "Short description"},
		db.SiteRecord{ID: 1, Domain: "macwelltechnologies.com"},
		[]string{"https://macwelltechnologies.com/services/crm-development"},
		`{}`,
		nil,
	)
	if len(changes) != 2 || changes[0].Path != OverridesFilePath || !strings.Contains(diff, "/services/crm-development") {
		t.Fatalf("expected live overrides + proposal files, got %+v", changes)
	}
}
