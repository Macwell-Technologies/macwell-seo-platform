package openapi

import (
	"encoding/json"
	"testing"
)

func TestEmbeddedOpenAPISpecValid(t *testing.T) {
	rawJSON, err := SpecJSON()
	if err != nil {
		t.Fatalf("SpecJSON failed: %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		t.Fatalf("SpecJSON invalid json: %v", err)
	}
	if doc["openapi"] != "3.1.0" {
		t.Fatalf("expected OpenAPI 3.1.0, got %v", doc["openapi"])
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok || len(paths) < 8 {
		t.Fatalf("expected paths map in OpenAPI spec, got %v", doc["paths"])
	}
	for _, requiredPath := range []string{
		"/healthz", "/readyz", "/api/v1/auth/login", "/api/v1/overview", "/api/v1/sites",
		"/api/v1/integrations/status", "/api/v1/integrations/google/connect", "/api/v1/gsc/analytics",
		"/api/v1/ga4/organic-pages", "/api/v1/gbp/locations",
		"/api/v1/crawls", "/api/v1/seo/audit", "/api/v1/seo/findings",
		"/api/v1/keywords/opportunities", "/api/v1/pagespeed/audit",
		"/api/v1/intelligence/opportunities", "/api/v1/competitors/analyze", "/api/v1/competitors/discover",
		"/api/v1/agent/status", "/api/v1/agent/schedules", "/api/v1/agent/tasks",
		"/api/v1/agent/approvals", "/api/v1/agent/changes", "/api/v1/agent/github/status", "/api/v1/agent/website-repo/status", "/api/v1/agent/llm/status",
		"/api/v1/content/briefs", "/api/v1/content/calendar", "/api/v1/internal-links", "/api/v1/backlinks", "/api/v1/reports",
	} {
		if _, exists := paths[requiredPath]; !exists {
			t.Fatalf("missing path %s in OpenAPI spec", requiredPath)
		}
	}
}
