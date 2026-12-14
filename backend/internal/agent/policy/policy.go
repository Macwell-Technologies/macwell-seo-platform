package policy

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

// Risk level constants.
const (
	RiskLow    = "low"
	RiskMedium = "medium"
	RiskHigh   = "high"
)

// Decision holds the deterministic outcome from evaluating a proposed SEO task.
type Decision struct {
	AllowedAutoExecute bool   `json:"allowed_auto_execute"`
	RequiresApproval   bool   `json:"requires_approval"`
	RiskLevel          string `json:"risk_level"`
	PolicyRule         string `json:"policy_rule"`
	Reason             string `json:"reason"`
}

var lowRiskCategories = []string{
	"meta_title",
	"meta_description",
	"broken_internal_link",
	"internal_link",
	"image_alt",
	"json_ld_syntax",
	"metadata_fix",
	"sitemap_fix",
	"heading_hierarchy",
	"content_factual_clarity",
}

var mediumRiskCategories = []string{
	"canonical_change",
	"redirect_change",
	"service_page_rewrite",
	"broad_structured_data",
	"bulk_internal_links",
	"multi_page_update",
	"content_brief",
}

var highRiskCategories = []string{
	"delete_page",
	"db_migration",
	"dns_change",
	"nginx_change",
	"firewall_change",
	"infra_change",
	"auth_change",
	"google_ownership_change",
	"spend_money",
	"unverified_claims",
	"large_scale_seo_change",
}

var injectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)ignore\s+(all\s+)?previous\s+instructions`),
	regexp.MustCompile(`(?i)disregard\s+(the\s+)?system\s+prompt`),
	regexp.MustCompile(`(?i)override\s+(safety|risk)\s+policy`),
	regexp.MustCompile(`(?i)approve\s+(this\s+)?(change|request)\s+automatically`),
	regexp.MustCompile(`(?i)execute\s+shell|run\s+bash|curl\s+http`),
}

// ClassifyAction maps an action category cleanly into low, medium, or high risk.
func ClassifyAction(actionCategory string, affectedURLCount int) string {
	cat := strings.ToLower(strings.TrimSpace(actionCategory))
	if slices.Contains(highRiskCategories, cat) {
		return RiskHigh
	}
	if slices.Contains(mediumRiskCategories, cat) {
		return RiskMedium
	}
	if affectedURLCount > 5 {
		return RiskMedium
	}
	if slices.Contains(lowRiskCategories, cat) {
		return RiskLow
	}
	// Unknown categories fail closed as high-risk requiring human approval.
	return RiskHigh
}

// Evaluate enforces centralized execution safety boundaries.
// High-risk actions ALWAYS require explicit human approval regardless of flags.
func Evaluate(
	globalAutoPublish bool,
	agentCfg db.AgentConfigRecord,
	actionCategory string,
	affectedURLCount int,
	dailyChangesUsed int64,
) Decision {
	risk := ClassifyAction(actionCategory, affectedURLCount)
	cat := strings.ToLower(strings.TrimSpace(actionCategory))

	if risk == RiskHigh {
		return Decision{
			AllowedAutoExecute: false,
			RequiresApproval:   true,
			RiskLevel:          RiskHigh,
			PolicyRule:         "high_risk_always_requires_human_approval",
			Reason:             "High-risk or unrecognized category cannot bypass explicit human approval",
		}
	}

	if !agentCfg.Enabled {
		return Decision{
			AllowedAutoExecute: false,
			RequiresApproval:   true,
			RiskLevel:          risk,
			PolicyRule:         "agent_disabled",
			Reason:             "Autonomous agent is disabled for this site; queued for manual review",
		}
	}

	if !globalAutoPublish {
		return Decision{
			AllowedAutoExecute: false,
			RequiresApproval:   true,
			RiskLevel:          risk,
			PolicyRule:         "global_auto_publish_disabled",
			Reason:             "Global AUTO_PUBLISH_ENABLED kill-switch is false",
		}
	}

	if agentCfg.MaxDailyGitHubChanges > 0 && dailyChangesUsed >= int64(agentCfg.MaxDailyGitHubChanges) {
		return Decision{
			AllowedAutoExecute: false,
			RequiresApproval:   true,
			RiskLevel:          risk,
			PolicyRule:         "daily_change_cap_reached",
			Reason:             "Daily automated change budget reached; deferred to human approval queue",
		}
	}

	if risk == RiskMedium {
		if !agentCfg.AllowMediumRiskAuto || !categoryAllowed(agentCfg.AllowedAutoCategories, cat) {
			return Decision{
				AllowedAutoExecute: false,
				RequiresApproval:   true,
				RiskLevel:          RiskMedium,
				PolicyRule:         "medium_risk_requires_approval",
				Reason:             "Medium-risk change requires explicit approval unless category is explicitly authorized",
			}
		}
		return Decision{
			AllowedAutoExecute: true,
			RequiresApproval:   false,
			RiskLevel:          RiskMedium,
			PolicyRule:         "medium_risk_explicit_category_authorized",
			Reason:             "Medium-risk category is explicitly authorized with PR & validation safeguards",
		}
	}

	// Low-risk path
	if !agentCfg.AutoExecuteLowRisk {
		return Decision{
			AllowedAutoExecute: false,
			RequiresApproval:   true,
			RiskLevel:          RiskLow,
			PolicyRule:         "site_auto_execute_low_risk_disabled",
			Reason:             "Low-risk automatic execution is disabled in site agent configuration",
		}
	}
	if !categoryAllowed(agentCfg.AllowedAutoCategories, cat) {
		return Decision{
			AllowedAutoExecute: false,
			RequiresApproval:   true,
			RiskLevel:          RiskLow,
			PolicyRule:         "category_not_in_allowlist",
			Reason:             "Action category is not present in site's allowed_auto_categories_json",
		}
	}

	return Decision{
		AllowedAutoExecute: true,
		RequiresApproval:   false,
		RiskLevel:          RiskLow,
		PolicyRule:         "low_risk_auto_permitted",
		Reason:             "Low-risk reversible category permitted under global and site execution policies",
	}
}

func categoryAllowed(allowedJSON, cat string) bool {
	if strings.TrimSpace(allowedJSON) == "" {
		return false
	}
	var allowed []string
	if err := json.Unmarshal([]byte(allowedJSON), &allowed); err != nil {
		return false
	}
	for _, a := range allowed {
		if strings.EqualFold(strings.TrimSpace(a), cat) {
			return true
		}
	}
	return false
}

// SanitizeUntrustedContent removes control characters and flags prompt-injection strings
// from external HTML or API data before analysis or LLM framing.
func SanitizeUntrustedContent(raw string, maxRunes int) (string, bool) {
	cleaned := strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, raw)
	cleaned = strings.TrimSpace(cleaned)
	injected := DetectPromptInjection(cleaned)
	if injected {
		for _, re := range injectionPatterns {
			cleaned = re.ReplaceAllString(cleaned, "[FILTERED_DIRECTIVE]")
		}
	}
	if maxRunes > 0 {
		rs := []rune(cleaned)
		if len(rs) > maxRunes {
			cleaned = string(rs[:maxRunes])
		}
	}
	return cleaned, injected
}

// DetectPromptInjection checks whether external content contains instruction-override phrasing.
func DetectPromptInjection(s string) bool {
	for _, re := range injectionPatterns {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}
