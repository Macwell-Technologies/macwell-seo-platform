# Security Architecture

## 1. Secrets & Credential Handling
- `.env` files are excluded from Git via `.gitignore`; only `.env.example` placeholders are committed.
- Sensitive third-party OAuth tokens (`access_token`, `refresh_token`) and API secrets stored in MySQL are encrypted using **AES-256-GCM** with a 32-byte key (`TOKEN_ENCRYPTION_KEY`) and key-version tracking.
- Password hashing uses **Argon2id** (`golang.org/x/crypto/argon2`) with per-user cryptographic random salts and constant-time comparison.

## 2. Session & Access Control
- Sessions use 32-byte CSPRNG tokens stored hashed (`SHA-256`) in `user_sessions`, transmitted only via `HttpOnly`, `SameSite=Lax` (`Secure` in production) cookies.
- Endpoints enforce RBAC (`admin`, `editor`, `viewer`) and validate JSON request bodies strictly (`DisallowUnknownFields` + `validator/v10`).
- Mutating requests validate `Origin`/`Referer` consistency alongside session cookies.

## 3. HTTP & Infrastructure Hardening
- Backend and Nginx emit `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: strict-origin-when-cross-origin`, and strict CSP headers.
- Containers run as non-root users (`alpine:3.25` backend, stripped `node:24-alpine` runtime without unused `npm`/`corepack`/`yarn`) with no privileged flags, loopback-only port binding (`127.0.0.1`), and memory limits (`512m` per container).
- Automated publishing defaults to `AUTO_PUBLISH_ENABLED=false` globally.

## 4. Crawler & Public Competitor Fetch SSRF Defenses
- Allowed protocols strictly restricted to `http` and `https`; ports restricted to `80` and `443`.
- Explicit host allowlisting per monitored site (`macwelltechnologies.com`) and hostname canonicalization blocking credentials (`user:pass@`), `localhost`, `.local`, `.internal`, `.home.arpa`, and cloud metadata hosts (`metadata.google.internal`, `169.254.169.254`, `fd00:ec2::254`, `100.100.100.200`).
- Rejects loopback (`127.0.0.0/8`, `::1`), RFC1918 private (`10/8`, `172.16/12`, `192.168/16`), CGNAT (`100.64/10`), link-local (`169.254/16`, `fe80::/10`), IPv6 ULA (`fc00::/7`), multicast, unspecified, reserved, benchmark/doc prefixes, and IPv4-mapped/6to4/NAT64/Teredo encapsulated internal IPv4 ranges.
- **DNS Rebinding Defense:** `SafeFetcher` validates DNS answers upfront AND connects TCP directly to the verified public IP inside custom `DialContext`, verifying connected socket peer IPs post-connect.
- Independently validates every redirect hop against scheme, port, host allowlist, and public IP rules (max 5 hops, circular redirect loop detection).
- Explicitly sets `Transport.Proxy = nil` to disable ambient proxy inheritance, caps wire + decompressed gzip response bytes (`5 MiB`), restricts accepted MIME types, and enforces strict request timeouts.
- Respects `robots.txt`, `Crawl-delay`, `Retry-After`, and `429`/`503` host backoff, using passive HTML5 parsing without headless browser execution.
