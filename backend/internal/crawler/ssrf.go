package crawler

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	DefaultMaxResponseBytes = 5 << 20 // 5 MiB max compressed/wire or uncompressed body
	DefaultMaxRedirects     = 5
	DefaultUserAgent        = "MacwellSEOBot/1.0 (+https://macwelltechnologies.com)"
)

var (
	ErrBlockedURL       = errors.New("url blocked by SSRF security policy")
	ErrTooManyRedirects = errors.New("redirect limit exceeded")
	ErrRedirectLoop     = errors.New("redirect loop detected")
	ErrResponseTooLarge = errors.New("response exceeded maximum allowed size")
	ErrUnsupportedType  = errors.New("unsupported content type")
)

var blockedMetadataHosts = map[string]struct{}{
	"metadata.google.internal": {},
	"metadata":                 {},
	"instance-data":            {},
	"metadata.azure.com":       {},
	"localhost":                {},
}

// DNSResolver abstracts IP resolution so security tests can deterministically test rebinding and failures.
type DNSResolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

type netDNSResolver struct{}

func (netDNSResolver) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		if addr, ok := netip.AddrFromSlice(ip.IP); ok {
			out = append(out, addr.Unmap())
		}
	}
	return out, nil
}

// SecurityPolicy governs SSRF, redirect, DNS rebinding, and size guardrails for outbound HTTP fetches.
type SecurityPolicy struct {
	AllowedHosts         map[string]struct{}
	AllowAnyPublicHost   bool
	AllowHTTP            bool
	MaxRedirects         int
	MaxResponseBytes     int64
	RequestTimeout       time.Duration
	Resolver             DNSResolver
	allowLoopbackForTest bool
	allowAnyPortForTest  bool
}

// NewSitePolicy creates a strict SSRF policy scoped only to explicitly authorized target hostnames.
func NewSitePolicy(allowedHosts []string) SecurityPolicy {
	set := make(map[string]struct{}, len(allowedHosts))
	for _, h := range allowedHosts {
		if norm, err := NormalizeHostname(h); err == nil {
			set[norm] = struct{}{}
		}
	}
	return SecurityPolicy{
		AllowedHosts:     set,
		AllowHTTP:        true,
		MaxRedirects:     DefaultMaxRedirects,
		MaxResponseBytes: DefaultMaxResponseBytes,
		RequestTimeout:   15 * time.Second,
		Resolver:         netDNSResolver{},
	}
}

// NewPublicFetchPolicy creates a strict SSRF policy permitting only explicitly verified public HTTP/HTTPS destinations.
func NewPublicFetchPolicy() SecurityPolicy {
	p := NewSitePolicy(nil)
	p.AllowAnyPublicHost = true
	return p
}

// EnableTestLoopbackTransport enables loopback/custom ports strictly inside `go test` runs.
func (p SecurityPolicy) EnableTestLoopbackTransport() SecurityPolicy {
	if !testing.Testing() {
		panic("EnableTestLoopbackTransport called outside go test")
	}
	p.allowLoopbackForTest = true
	p.allowAnyPortForTest = true
	return p
}

// NormalizeHostname canonicalizes a hostname and rejects malformed or local/internal names.
func NormalizeHostname(raw string) (string, error) {
	h := strings.TrimSpace(raw)
	h = strings.TrimSuffix(h, ".")
	h = strings.ToLower(h)
	if h == "" || len(h) > 253 {
		return "", fmt.Errorf("%w: empty or overlong hostname", ErrBlockedURL)
	}
	if strings.ContainsAny(h, " /\\@:?#%[]") {
		return "", fmt.Errorf("%w: invalid characters in hostname", ErrBlockedURL)
	}
	if _, blocked := blockedMetadataHosts[h]; blocked {
		return "", fmt.Errorf("%w: blocked hostname %q", ErrBlockedURL, h)
	}
	for _, suffix := range []string{".localhost", ".local", ".internal", ".home.arpa", ".localdomain"} {
		if strings.HasSuffix(h, suffix) {
			return "", fmt.Errorf("%w: local/internal suffix rejected", ErrBlockedURL)
		}
	}
	return h, nil
}

// IsPublicAddr validates that a resolved IP is globally routable unicast (blocking private, loopback, link-local, metadata, multicast, reserved, and NAT64/6to4 tricks).
func IsPublicAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() {
		return false
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}

	if addr.Is4() {
		b := addr.As4()
		// 0.0.0.0/8 ("this" network)
		if b[0] == 0 {
			return false
		}
		// 100.64.0.0/10 (CGNAT / shared address space, Alibaba metadata 100.100.100.200)
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return false
		}
		// 169.254.0.0/16 (link-local & cloud metadata 169.254.169.254)
		if b[0] == 169 && b[1] == 254 {
			return false
		}
		// 192.0.0.0/24 (IETF protocol assignments) & 192.0.2.0/24 (TEST-NET-1)
		if b[0] == 192 && b[1] == 0 && (b[2] == 0 || b[2] == 2) {
			return false
		}
		// 198.18.0.0/15 (benchmarking) & 198.51.100.0/24 (TEST-NET-2)
		if (b[0] == 198 && (b[1] == 18 || b[1] == 19)) || (b[0] == 198 && b[1] == 51 && b[2] == 100) {
			return false
		}
		// 203.0.113.0/24 (TEST-NET-3)
		if b[0] == 203 && b[1] == 0 && b[2] == 113 {
			return false
		}
		// 240.0.0.0/4 (reserved / limited broadcast 255.255.255.255)
		if b[0] >= 240 {
			return false
		}
		return true
	}

	// IPv6 checks
	b := addr.As16()
	// Documentation prefix 2001:db8::/32
	if b[0] == 0x20 && b[1] == 0x01 && b[2] == 0x0d && b[3] == 0xb8 {
		return false
	}
	// AWS EC2 metadata fd00:ec2::254 (already covered by IsPrivate fc00::/7, explicit guard)
	if b[0] == 0xfd {
		return false
	}
	// 6to4 (2002::/16) — inspect embedded IPv4 bytes [2:6]
	if b[0] == 0x20 && b[1] == 0x02 {
		embedded := netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]})
		if !IsPublicAddr(embedded) {
			return false
		}
	}
	// NAT64 (64:ff9b::/96 or 64:ff9b:1::/48) — inspect trailing IPv4 bytes [12:16]
	if b[0] == 0x00 && b[1] == 0x64 && b[2] == 0xff && b[3] == 0x9b {
		embedded := netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
		if !IsPublicAddr(embedded) {
			return false
		}
	}
	// Teredo (2001:0000::/32) — block tunneling bypasses cleanly
	if b[0] == 0x20 && b[1] == 0x01 && b[2] == 0x00 && b[3] == 0x00 {
		return false
	}
	return true
}

// ValidateURLAndResolve validates scheme, port, host allowlist, DNS resolution, and returns verified IPs.
func (p SecurityPolicy) ValidateURLAndResolve(ctx context.Context, rawURL string) (*url.URL, int, []netip.Addr, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, 0, nil, fmt.Errorf("%w: malformed URL", ErrBlockedURL)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && (!p.AllowHTTP || scheme != "http") {
		return nil, 0, nil, fmt.Errorf("%w: unsupported scheme %q", ErrBlockedURL, scheme)
	}
	if u.User != nil {
		return nil, 0, nil, fmt.Errorf("%w: credentials in URL rejected", ErrBlockedURL)
	}

	rawHost := u.Hostname()
	host, err := NormalizeHostname(rawHost)
	if err != nil && (!p.allowLoopbackForTest || (rawHost != "127.0.0.1" && rawHost != "::1" && rawHost != "localhost")) {
		return nil, 0, nil, err
	}
	if host == "" {
		host = strings.ToLower(rawHost)
	}

	port := 443
	if scheme == "http" {
		port = 80
	}
	if portStr := u.Port(); portStr != "" {
		parsedPort, convErr := strconv.Atoi(portStr)
		if convErr != nil || parsedPort < 1 || parsedPort > 65535 {
			return nil, 0, nil, fmt.Errorf("%w: invalid port", ErrBlockedURL)
		}
		if !p.allowAnyPortForTest {
			if (scheme == "http" && parsedPort != 80) || (scheme == "https" && parsedPort != 443) {
				return nil, 0, nil, fmt.Errorf("%w: non-standard port %d blocked", ErrBlockedURL, parsedPort)
			}
		}
		port = parsedPort
	}

	if !p.AllowAnyPublicHost {
		if _, ok := p.AllowedHosts[host]; !ok {
			return nil, 0, nil, fmt.Errorf("%w: hostname %q is not in authorized allowlist", ErrBlockedURL, host)
		}
	}

	// Literal IP check first.
	if literal, err := netip.ParseAddr(host); err == nil {
		unmapped := literal.Unmap()
		if !p.allowAllowedIP(unmapped) {
			return nil, 0, nil, fmt.Errorf("%w: destination IP %s blocked", ErrBlockedURL, unmapped)
		}
		return u, port, []netip.Addr{unmapped}, nil
	}

	resolver := p.Resolver
	if resolver == nil {
		resolver = netDNSResolver{}
	}
	ips, err := resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("%w: dns lookup failed: %v", ErrBlockedURL, err)
	}
	if len(ips) == 0 {
		return nil, 0, nil, fmt.Errorf("%w: dns returned no IP addresses", ErrBlockedURL)
	}

	verified := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		unmapped := ip.Unmap()
		if !p.allowAllowedIP(unmapped) {
			return nil, 0, nil, fmt.Errorf("%w: resolved non-public IP %s rejected", ErrBlockedURL, unmapped)
		}
		verified = append(verified, unmapped)
	}
	return u, port, verified, nil
}

func (p SecurityPolicy) allowAllowedIP(addr netip.Addr) bool {
	if IsPublicAddr(addr) {
		return true
	}
	return p.allowLoopbackForTest && testing.Testing() && addr.IsLoopback()
}

// FetchOutcome holds the result of a safe HTTP fetch including full redirect trace and body.
type FetchOutcome struct {
	RequestedURL    string
	FinalURL        string
	StatusCode      int
	RedirectChain   []string
	RedirectHops    int
	ContentType     string
	ContentEncoding string
	XRobotsTag      string
	RetryAfter      string
	TTFBMS          uint32
	ResponseBytes   int
	Body            []byte
}

// SafeFetcher performs SSRF-protected, proxy-disabled, size-limited HTTP requests.
type SafeFetcher struct {
	policy    SecurityPolicy
	userAgent string
}

// NewSafeFetcher creates an SSRF-safe fetcher adhering to the supplied SecurityPolicy.
func NewSafeFetcher(policy SecurityPolicy, userAgent string) *SafeFetcher {
	if policy.MaxResponseBytes <= 0 {
		policy.MaxResponseBytes = DefaultMaxResponseBytes
	}
	if policy.MaxRedirects <= 0 {
		policy.MaxRedirects = DefaultMaxRedirects
	}
	if policy.RequestTimeout <= 0 {
		policy.RequestTimeout = 15 * time.Second
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = DefaultUserAgent
	}
	return &SafeFetcher{policy: policy, userAgent: userAgent}
}

// Fetch executes GET on rawURL, validating initial URL, connected socket IP (preventing DNS rebinding), and every redirect hop.
func (f *SafeFetcher) Fetch(ctx context.Context, rawURL string, acceptTypes ...string) (FetchOutcome, error) {
	reqCtx, cancel := context.WithTimeout(ctx, f.policy.RequestTimeout)
	defer cancel()

	redirectChain := []string{}
	seenRedirects := map[string]struct{}{}
	seenRedirects[strings.TrimSpace(rawURL)] = struct{}{}

	baseDialer := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 15 * time.Second,
	}

	transport := &http.Transport{
		Proxy: nil, // Explicitly disable HTTP_PROXY / HTTPS_PROXY env inheritance.
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		DisableKeepAlives:     true,
		DisableCompression:    true, // Manage gzip decompression explicitly with bounded reader to stop decompression bombs.
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			if network != "tcp" && network != "tcp4" && network != "tcp6" {
				return nil, fmt.Errorf("%w: non-tcp network blocked", ErrBlockedURL)
			}
			host, portStr, splitErr := net.SplitHostPort(addr)
			if splitErr != nil {
				return nil, fmt.Errorf("%w: invalid dial target", ErrBlockedURL)
			}
			synthScheme := "http"
			if portStr == "443" {
				synthScheme = "https"
			}
			_, port, ips, vErr := f.policy.ValidateURLAndResolve(dctx, fmt.Sprintf("%s://%s", synthScheme, net.JoinHostPort(host, portStr)))
			if vErr != nil {
				return nil, vErr
			}

			var lastErr error
			for _, ip := range ips {
				if !f.policy.allowAllowedIP(ip) {
					return nil, fmt.Errorf("%w: rebinding/non-public IP %s", ErrBlockedURL, ip)
				}
				target := net.JoinHostPort(ip.String(), strconv.Itoa(port))
				conn, dErr := baseDialer.DialContext(dctx, network, target)
				if dErr != nil {
					lastErr = dErr
					continue
				}
				// Verify connected peer IP as an additional post-connect guard against TOCTOU/rebinding.
				if tcpAddr, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
					if peerIP, okIP := netip.AddrFromSlice(tcpAddr.IP); okIP {
						if !f.policy.allowAllowedIP(peerIP.Unmap()) {
							_ = conn.Close()
							return nil, fmt.Errorf("%w: connected socket peer IP %s rejected", ErrBlockedURL, peerIP)
						}
					}
				}
				return conn, nil
			}
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, fmt.Errorf("%w: unable to connect to validated host", ErrBlockedURL)
		},
	}
	defer transport.CloseIdleConnections()

	// Validate initial URL eagerly before building client request so domain/IP/port blocks fail fast cleanly.
	if _, _, _, err := f.policy.ValidateURLAndResolve(reqCtx, rawURL); err != nil {
		return FetchOutcome{RequestedURL: rawURL}, err
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   f.policy.RequestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= f.policy.MaxRedirects {
				return ErrTooManyRedirects
			}
			nextURL := req.URL.String()
			if _, exists := seenRedirects[nextURL]; exists {
				return ErrRedirectLoop
			}
			seenRedirects[nextURL] = struct{}{}
			if _, _, _, vErr := f.policy.ValidateURLAndResolve(req.Context(), nextURL); vErr != nil {
				return vErr
			}
			redirectChain = append(redirectChain, nextURL)
			return nil
		},
	}

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return FetchOutcome{RequestedURL: rawURL}, err
	}
	req.Header.Set("User-Agent", f.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,text/plain;q=0.8")
	req.Header.Set("Accept-Encoding", "gzip")

	start := time.Now()
	resp, err := client.Do(req)
	ttfb := time.Since(start).Milliseconds()
	if ttfb < 0 {
		ttfb = 0
	}
	if err != nil {
		return FetchOutcome{
			RequestedURL:  rawURL,
			RedirectChain: redirectChain,
			RedirectHops:  len(redirectChain),
		}, err
	}
	defer resp.Body.Close()

	ctype := strings.TrimSpace(strings.ToLower(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	out := FetchOutcome{
		RequestedURL:    rawURL,
		FinalURL:        resp.Request.URL.String(),
		StatusCode:      resp.StatusCode,
		RedirectChain:   redirectChain,
		RedirectHops:    len(redirectChain),
		ContentType:     ctype,
		ContentEncoding: strings.TrimSpace(strings.ToLower(resp.Header.Get("Content-Encoding"))),
		XRobotsTag:      strings.TrimSpace(resp.Header.Get("X-Robots-Tag")),
		RetryAfter:      strings.TrimSpace(resp.Header.Get("Retry-After")),
		TTFBMS:          uint32(minInt64(ttfb, 1_000_000)), // #nosec G115 -- clamped non-negative
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 && len(acceptTypes) > 0 && ctype != "" {
		allowed := false
		for _, a := range acceptTypes {
			if ctype == a {
				allowed = true
				break
			}
		}
		if !allowed {
			return out, fmt.Errorf("%w: %s", ErrUnsupportedType, ctype)
		}
	}

	limitedWire := io.LimitReader(resp.Body, f.policy.MaxResponseBytes+1)
	var bodyReader io.Reader = limitedWire
	if out.ContentEncoding == "gzip" {
		gz, gzErr := gzip.NewReader(limitedWire)
		if gzErr != nil {
			return out, fmt.Errorf("open gzip response: %w", gzErr)
		}
		defer gz.Close()
		bodyReader = io.LimitReader(gz, f.policy.MaxResponseBytes+1)
	}

	body, readErr := io.ReadAll(bodyReader)
	if readErr != nil {
		return out, fmt.Errorf("read response body: %w", readErr)
	}
	if int64(len(body)) > f.policy.MaxResponseBytes {
		return out, ErrResponseTooLarge
	}
	out.Body = body
	out.ResponseBytes = len(body)
	return out, nil
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
