---
name: appsec-review
description: Mandatory application security gate for b3core. Use at the end of every feature, before it is called done, or when asked for a security review of Go, Svelte or SQL changes.
---

# AppSec review

Review the changed files and the code paths they reach. Read the code and do not assume a control exists.

## Checklist

**Go backend**
- SQL is parameterised, with no string formatting in `ORDER BY`, `LIMIT`, `IN` or identifiers.
- Tenant and user come from the authenticated context, so there is no IDOR.
- Requests are validated. Responses are DTOs, with no database structs or sensitive fields.
- Token checks fix the signing method and validate expiry, issuer and audience.
- Outbound requests cannot be steered to internal hosts (SSRF), including admin-configured URLs.
- No path traversal or command execution, including when extracting downloaded archives.
- HTTP server timeouts, body size limits and explicit CORS origins are set.
- State-changing requests that use cookies have CSRF protection.
- No hardcoded secrets, and no personal data or secrets in logs, events or errors.

**Svelte frontend**
- No unsanitised HTML and no unsafe URL protocols.
- No tokens in web storage and no secrets in the bundle.

**PostgreSQL**
- Tenant-scoped tables force RLS and have an isolation test.
- Roles have least privilege, and access runs inside a tenant transaction.
- Passwords use Argon2id. Stored secrets use AES-256-GCM with a unique nonce.

## Report

For each finding give: file and line, severity (Critical, High or Medium), risk, and fixed code. List the areas checked that had no findings, and anything that could not be checked.

Critical and High findings block completion. Fix each one test-first, with a test that reproduces it.
