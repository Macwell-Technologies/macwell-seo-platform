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
- Containers run as non-root users with no privileged flags, loopback-only port binding (`127.0.0.1`), and memory limits.
- Automated publishing defaults to `AUTO_PUBLISH_ENABLED=false` globally.
