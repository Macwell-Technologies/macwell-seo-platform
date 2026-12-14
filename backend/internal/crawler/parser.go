package crawler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strings"

	"golang.org/x/net/html"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/crypto"
)

var trackingQueryPrefixes = []string{"utm_", "fbclid", "gclid", "msclkid", "mc_cid", "mc_eid"}

// ParsedLink describes a discovered anchor tag on a page.
type ParsedLink struct {
	TargetURL  string
	AnchorText string
	Rel        string
	IsInternal bool
}

// ParsedImage describes an image tag extracted from HTML.
type ParsedImage struct {
	URL           string
	AltText       string
	HasAlt        bool
	EmptyAlt      bool
	WidthAttr     string
	HeightAttr    string
	HasDimensions bool
	FormatHint    string
}

// ParsedStructuredData describes one JSON-LD script block and its structural validation.
type ParsedStructuredData struct {
	SchemaType       string
	IsValidJSON      bool
	ValidationErrors []string
	RawJSON          string
}

// PageAnalysis holds all deterministic HTML/SEO signals extracted from a crawled page.
type PageAnalysis struct {
	Title                  string
	MetaDescription        string
	CanonicalURL           string
	MetaRobots             string
	HasViewport            bool
	HasOGTitle             bool
	HasOGDescription       bool
	H1Texts                []string
	H2Texts                []string
	EmptyHeadings          int
	HeadingHierarchyIssues []string
	WordCount              int
	ContentHash            string
	Links                  []ParsedLink
	OutboundInternal       int
	OutboundExternal       int
	Images                 []ParsedImage
	ImagesMissingAlt       int
	ImagesEmptyAlt         int
	ImagesMissingDims      int
	BlockingHeadScripts    int
	BlockingStylesheets    int
	StructuredData         []ParsedStructuredData
}

// NormalizeURL resolves or canonicalizes an HTTP(S) URL cleanly, removing fragments and default ports.
func NormalizeURL(raw string, stripTracking bool) (normalized string, hasNonTrackingQuery bool, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false, err
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false, fmt.Errorf("unsupported url scheme %q", u.Scheme)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return "", false, fmt.Errorf("empty host")
	}
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		u.Host = host + ":" + port
	} else {
		u.Host = host
	}
	u.Scheme = scheme
	u.Fragment = ""

	if u.Path == "" {
		u.Path = "/"
	} else if u.Path != "/" {
		u.Path = strings.TrimRight(u.Path, "/")
		if u.Path == "" {
			u.Path = "/"
		}
	}

	if u.RawQuery != "" {
		q := u.Query()
		if stripTracking {
			for k := range q {
				lk := strings.ToLower(k)
				for _, prefix := range trackingQueryPrefixes {
					if lk == prefix || strings.HasPrefix(lk, prefix) {
						q.Del(k)
						break
					}
				}
			}
		}
		u.RawQuery = q.Encode()
		hasNonTrackingQuery = len(q) > 0
	}
	return u.String(), hasNonTrackingQuery, nil
}

func extractLowerHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
}

// AnalyzeHTML extracts deterministic SEO, heading, link, image, and JSON-LD metadata from HTML bytes.
func AnalyzeHTML(baseURLStr string, body []byte, allowedHosts map[string]struct{}) PageAnalysis {
	analysis := PageAnalysis{}
	baseURL, _ := url.Parse(baseURLStr)

	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return analysis
	}

	var textBuilder strings.Builder
	var lastHeadingLevel int
	seenLinks := map[string]struct{}{}
	seenImages := map[string]struct{}{}

	var walk func(n *html.Node, inHead, inSkipText bool)
	walk = func(n *html.Node, inHead, inSkipText bool) {
		if n.Type == html.TextNode && !inSkipText {
			txt := strings.TrimSpace(n.Data)
			if txt != "" {
				textBuilder.WriteString(txt)
				textBuilder.WriteByte(' ')
			}
		}

		nextHead := inHead
		nextSkip := inSkipText

		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			switch tag {
			case "head":
				nextHead = true
				nextSkip = true
			case "script":
				if hasAttrValue(n, "type", "application/ld+json") {
					raw := strings.TrimSpace(collectNodeText(n))
					if raw != "" {
						analysis.StructuredData = append(analysis.StructuredData, validateJSONLD(raw))
					}
				} else if inHead && getAttr(n, "src") != "" && !hasBoolAttr(n, "async") && !hasBoolAttr(n, "defer") {
					if !strings.EqualFold(getAttr(n, "type"), "module") {
						analysis.BlockingHeadScripts++
					}
				}
				nextSkip = true
			case "style", "noscript", "template", "svg":
				nextSkip = true
			case "title":
				if analysis.Title == "" {
					analysis.Title = collapseWS(collectNodeText(n))
				}
				nextSkip = true
			case "meta":
				name := strings.ToLower(strings.TrimSpace(getAttr(n, "name")))
				prop := strings.ToLower(strings.TrimSpace(getAttr(n, "property")))
				content := collapseWS(getAttr(n, "content"))
				switch {
				case name == "description" && analysis.MetaDescription == "":
					analysis.MetaDescription = content
				case name == "robots":
					if analysis.MetaRobots != "" {
						analysis.MetaRobots += ", " + content
					} else {
						analysis.MetaRobots = content
					}
				case name == "viewport" && content != "":
					analysis.HasViewport = true
				case prop == "og:title" && content != "":
					analysis.HasOGTitle = true
				case prop == "og:description" && content != "":
					analysis.HasOGDescription = true
				}
			case "link":
				rels := strings.Fields(strings.ToLower(getAttr(n, "rel")))
				href := strings.TrimSpace(getAttr(n, "href"))
				for _, rel := range rels {
					if rel == "canonical" && analysis.CanonicalURL == "" && href != "" {
						analysis.CanonicalURL = resolveLinkURL(baseURL, href)
					}
					if rel == "stylesheet" && inHead && href != "" {
						media := strings.ToLower(strings.TrimSpace(getAttr(n, "media")))
						if media == "" || media == "all" || media == "screen" {
							analysis.BlockingStylesheets++
						}
					}
				}
			case "h1", "h2", "h3", "h4", "h5", "h6":
				level := int(tag[1] - '0')
				txt := collapseWS(collectNodeText(n))
				if txt == "" {
					analysis.EmptyHeadings++
				} else {
					if level == 1 {
						analysis.H1Texts = append(analysis.H1Texts, txt)
					} else if level == 2 && len(analysis.H2Texts) < 25 {
						analysis.H2Texts = append(analysis.H2Texts, txt)
					}
				}
				if lastHeadingLevel > 0 && level > lastHeadingLevel+1 {
					issue := fmt.Sprintf("Skipped heading level h%d -> h%d", lastHeadingLevel, level)
					if len(analysis.HeadingHierarchyIssues) < 10 {
						analysis.HeadingHierarchyIssues = append(analysis.HeadingHierarchyIssues, issue)
					}
				}
				lastHeadingLevel = level
			case "a":
				href := strings.TrimSpace(getAttr(n, "href"))
				if resolved := resolveHTTPHref(baseURL, href); resolved != "" {
					if norm, _, normErr := NormalizeURL(resolved, true); normErr == nil {
						if _, dup := seenLinks[norm]; !dup && len(analysis.Links) < 500 {
							seenLinks[norm] = struct{}{}
							host := extractLowerHost(norm)
							_, isInternal := allowedHosts[host]
							if isInternal {
								analysis.OutboundInternal++
							} else {
								analysis.OutboundExternal++
							}
							analysis.Links = append(analysis.Links, ParsedLink{
								TargetURL:  norm,
								AnchorText: collapseWS(collectNodeText(n)),
								Rel:        strings.ToLower(collapseWS(getAttr(n, "rel"))),
								IsInternal: isInternal,
							})
						}
					}
				}
			case "img":
				src := strings.TrimSpace(getAttr(n, "src"))
				if src == "" {
					src = strings.TrimSpace(getAttr(n, "data-src"))
				}
				resolved := src
				if baseURL != nil && src != "" && !strings.HasPrefix(strings.ToLower(src), "data:") {
					resolved = resolveLinkURL(baseURL, src)
				}
				if resolved != "" {
					if _, dup := seenImages[resolved]; !dup && len(analysis.Images) < 200 {
						seenImages[resolved] = struct{}{}
						altVal, hasAlt := findAttr(n, "alt")
						altClean := collapseWS(altVal)
						emptyAlt := hasAlt && altClean == ""
						w := strings.TrimSpace(getAttr(n, "width"))
						h := strings.TrimSpace(getAttr(n, "height"))
						hasDims := w != "" && h != ""
						if !hasAlt {
							analysis.ImagesMissingAlt++
						} else if emptyAlt {
							analysis.ImagesEmptyAlt++
						}
						if !hasDims {
							analysis.ImagesMissingDims++
						}
						analysis.Images = append(analysis.Images, ParsedImage{
							URL:           resolved,
							AltText:       altClean,
							HasAlt:        hasAlt,
							EmptyAlt:      emptyAlt,
							WidthAttr:     w,
							HeightAttr:    h,
							HasDimensions: hasDims,
							FormatHint:    imageFormatHint(resolved),
						})
					}
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, nextHead, nextSkip)
		}
	}

	walk(doc, false, false)

	plainText := collapseWS(textBuilder.String())
	if plainText != "" {
		words := strings.Fields(plainText)
		analysis.WordCount = len(words)
		analysis.ContentHash = crypto.HashTokenSHA256(strings.ToLower(plainText))
	}
	return analysis
}

func validateJSONLD(raw string) ParsedStructuredData {
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return ParsedStructuredData{
			SchemaType:       "Invalid",
			IsValidJSON:      false,
			ValidationErrors: []string{"invalid JSON syntax: " + err.Error()},
			RawJSON:          "",
		}
	}

	var nodes []map[string]any
	switch v := parsed.(type) {
	case map[string]any:
		if graph, ok := v["@graph"].([]any); ok {
			for _, g := range graph {
				if m, ok := g.(map[string]any); ok {
					nodes = append(nodes, m)
				}
			}
		} else {
			nodes = append(nodes, v)
		}
	case []any:
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				nodes = append(nodes, m)
			}
		}
	default:
		return ParsedStructuredData{
			SchemaType:       "Invalid",
			IsValidJSON:      true,
			ValidationErrors: []string{"JSON-LD root must be a JSON object or array of objects"},
			RawJSON:          raw,
		}
	}

	var errs []string
	var schemaTypes []string
	if m, ok := parsed.(map[string]any); ok {
		if ctxVal, hasCtx := m["@context"]; !hasCtx || strings.TrimSpace(fmt.Sprint(ctxVal)) == "" {
			errs = append(errs, "missing @context on JSON-LD root")
		}
	}

	for _, node := range nodes {
		t := extractSchemaType(node["@type"])
		if t == "" {
			errs = append(errs, "schema node missing @type")
			continue
		}
		schemaTypes = append(schemaTypes, t)
		switch t {
		case "Organization":
			if !hasNonEmptyKeys(node, "name") {
				errs = append(errs, "Organization schema missing name")
			}
			if !hasNonEmptyKeys(node, "url") {
				errs = append(errs, "Organization schema missing url")
			}
		case "LocalBusiness":
			if !hasNonEmptyKeys(node, "name") {
				errs = append(errs, "LocalBusiness schema missing name")
			}
			if _, ok := node["address"]; !ok {
				errs = append(errs, "LocalBusiness schema missing address")
			}
		case "Service":
			if !hasNonEmptyKeys(node, "name") && !hasNonEmptyKeys(node, "serviceType") {
				errs = append(errs, "Service schema missing name or serviceType")
			}
		case "BreadcrumbList":
			if items, ok := node["itemListElement"].([]any); !ok || len(items) == 0 {
				errs = append(errs, "BreadcrumbList schema missing itemListElement entries")
			}
		case "Article", "BlogPosting", "NewsArticle":
			if !hasNonEmptyKeys(node, "headline") {
				errs = append(errs, t+" schema missing headline")
			}
			if _, ok := node["author"]; !ok {
				errs = append(errs, t+" schema missing author")
			}
			if !hasNonEmptyKeys(node, "datePublished") {
				errs = append(errs, t+" schema missing datePublished")
			}
		}
	}

	schemaLabel := strings.Join(schemaTypes, ", ")
	if schemaLabel == "" {
		schemaLabel = "Unknown"
	}
	return ParsedStructuredData{
		SchemaType:       schemaLabel,
		IsValidJSON:      true,
		ValidationErrors: errs,
		RawJSON:          raw,
	}
}

func extractSchemaType(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case []any:
		var out []string
		for _, item := range t {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return strings.Join(out, ",")
	default:
		return ""
	}
}

func hasNonEmptyKeys(m map[string]any, key string) bool {
	val, ok := m[key]
	if !ok || val == nil {
		return false
	}
	return strings.TrimSpace(fmt.Sprint(val)) != ""
}

func resolveLinkURL(base *url.URL, rawHref string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawHref))
	if err != nil {
		return rawHref
	}
	if base != nil {
		parsed = base.ResolveReference(parsed)
	}
	return parsed.String()
}

func resolveHTTPHref(base *url.URL, rawHref string) string {
	low := strings.ToLower(strings.TrimSpace(rawHref))
	if low == "" || strings.HasPrefix(low, "#") || strings.HasPrefix(low, "mailto:") ||
		strings.HasPrefix(low, "tel:") || strings.HasPrefix(low, "javascript:") || strings.HasPrefix(low, "data:") {
		return ""
	}
	resolved := resolveLinkURL(base, rawHref)
	u, err := url.Parse(resolved)
	if err != nil {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return resolved
}

func imageFormatHint(assetURL string) string {
	low := strings.ToLower(assetURL)
	if strings.HasPrefix(low, "data:image/") {
		return "inline-data"
	}
	if u, err := url.Parse(low); err == nil {
		ext := strings.TrimPrefix(path.Ext(u.Path), ".")
		if ext != "" && len(ext) <= 12 {
			return ext
		}
	}
	return ""
}

func getAttr(n *html.Node, name string) string {
	v, _ := findAttr(n, name)
	return v
}

func findAttr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val, true
		}
	}
	return "", false
}

func hasBoolAttr(n *html.Node, name string) bool {
	_, ok := findAttr(n, name)
	return ok
}

func hasAttrValue(n *html.Node, name, expected string) bool {
	v, ok := findAttr(n, name)
	return ok && strings.EqualFold(strings.TrimSpace(v), expected)
}

func collectNodeText(n *html.Node) string {
	var b strings.Builder
	var rec func(*html.Node)
	rec = func(cur *html.Node) {
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
			b.WriteByte(' ')
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return b.String()
}

func collapseWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
