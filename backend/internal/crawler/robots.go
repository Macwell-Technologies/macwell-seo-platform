package crawler

import (
	"bufio"
	"bytes"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// RobotsRule represents a single Allow or Disallow path matcher.
type RobotsRule struct {
	Allow   bool
	Pattern string
}

// RobotsPolicy stores parsed robots.txt directives applicable to our crawler user agent.
type RobotsPolicy struct {
	Found      bool
	StatusCode int
	Rules      []RobotsRule
	CrawlDelay time.Duration
	Sitemaps   []string
}

// ParseRobotsTxt parses robots.txt according to standard longest-match precedence for agentName and "*".
func ParseRobotsTxt(raw []byte, agentName string) RobotsPolicy {
	policy := RobotsPolicy{Found: true}
	agentToken := strings.ToLower(strings.TrimSpace(agentName))
	if idx := strings.Index(agentToken, "/"); idx > 0 {
		agentToken = agentToken[:idx]
	}

	var specificRules []RobotsRule
	var wildcardRules []RobotsRule
	var specificDelay time.Duration
	var wildcardDelay time.Duration

	type groupMode int
	const (
		modeNone groupMode = iota
		modeWildcard
		modeSpecific
	)

	currentMode := modeNone
	sawDirective := false

	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		colon := strings.Index(line, ":")
		if colon < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:colon]))
		val := strings.TrimSpace(line[colon+1:])

		switch key {
		case "sitemap":
			if val != "" {
				policy.Sitemaps = appendUniqueStr(policy.Sitemaps, val)
			}
		case "user-agent":
			if sawDirective {
				currentMode = modeNone
				sawDirective = false
			}
			ua := strings.ToLower(val)
			if ua == "*" && currentMode == modeNone {
				currentMode = modeWildcard
			} else if ua != "" && agentToken != "" && strings.Contains(ua, agentToken) {
				currentMode = modeSpecific
			}
		case "disallow":
			sawDirective = true
			if val == "" {
				// Empty Disallow explicitly allows all paths.
				continue
			}
			r := RobotsRule{Allow: false, Pattern: val}
			switch currentMode {
			case modeSpecific:
				specificRules = append(specificRules, r)
			case modeWildcard:
				wildcardRules = append(wildcardRules, r)
			}
		case "allow":
			sawDirective = true
			if val == "" {
				continue
			}
			r := RobotsRule{Allow: true, Pattern: val}
			switch currentMode {
			case modeSpecific:
				specificRules = append(specificRules, r)
			case modeWildcard:
				wildcardRules = append(wildcardRules, r)
			}
		case "crawl-delay":
			sawDirective = true
			if secs, err := strconv.ParseFloat(val, 64); err == nil && secs > 0 && secs <= 30 {
				d := time.Duration(secs * float64(time.Second))
				switch currentMode {
				case modeSpecific:
					specificDelay = d
				case modeWildcard:
					wildcardDelay = d
				}
			}
		}
	}

	if len(specificRules) > 0 {
		policy.Rules = specificRules
	} else {
		policy.Rules = wildcardRules
	}
	if specificDelay > 0 {
		policy.CrawlDelay = specificDelay
	} else {
		policy.CrawlDelay = wildcardDelay
	}
	return policy
}

// Allows checks whether rawURL is permitted by parsed robots directives.
func (p RobotsPolicy) Allows(rawURL string) bool {
	if len(p.Rules) == 0 {
		return true
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}

	bestLen := -1
	bestAllow := true
	for _, r := range p.Rules {
		if matchRobotsPattern(path, r.Pattern) {
			l := len(r.Pattern)
			if l > bestLen || (l == bestLen && r.Allow) {
				bestLen = l
				bestAllow = r.Allow
			}
		}
	}
	return bestAllow
}

func matchRobotsPattern(path, pattern string) bool {
	if pattern == "" {
		return false
	}
	endAnchored := strings.HasSuffix(pattern, "$")
	if endAnchored {
		pattern = strings.TrimSuffix(pattern, "$")
	}
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		if endAnchored {
			return path == parts[0]
		}
		return strings.HasPrefix(path, parts[0])
	}

	pos := 0
	for i, part := range parts {
		if part == "" {
			continue
		}
		if i == 0 {
			if !strings.HasPrefix(path, part) {
				return false
			}
			pos = len(part)
			continue
		}
		idx := strings.Index(path[pos:], part)
		if idx < 0 {
			return false
		}
		pos += idx + len(part)
	}
	if endAnchored && !strings.HasSuffix(path, parts[len(parts)-1]) {
		return false
	}
	return true
}

func appendUniqueStr(slice []string, item string) []string {
	for _, existing := range slice {
		if existing == item {
			return slice
		}
	}
	return append(slice, item)
}
