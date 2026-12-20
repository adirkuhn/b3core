# Phase 2 design: accounts, configuration and admin console

Status: in progress since 2026-12-20. The user authorised all phases without separate approval.

## Scope

First-run setup, email and Google login, sessions, encrypted configuration, admin API and admin screens for events, outbox, dead letters and jobs.

Ingestion jobs arrive in Phase 3. Phase 2 provides the job run history and screen that they will use.

## Processes and roles

| Process | Serves | Database role |
|---|---|---|
| `cmd/api` | Login, sessions, account | `b3core_app` |
| `cmd/admin` | `/api/v1/admin/*` and setup | `b3core_admin` |

`b3core_admin` is a member of `b3core_app` and has extra read policies for all tenants. It still writes inside one tenant's transaction. `cmd/api` never holds its credentials. A reverse proxy serves both under one origin.

## Identity

- A user belongs to one tenant. An email address is unique on the platform, compared in lower case.
- Roles: `owner` and `member` in a tenant. `platform_admin` is a separate flag that only setup or another platform admin can set.
- Login must find a user before the tenant is known, which RLS prevents. Three `SECURITY DEFINER` functions cover exactly that: they find login data by email, login data by Google subject, and a valid session by token hash. They have a fixed `search_path`, and only `b3core_app` may execute them.

## Passwords and sessions

- Argon2id with 64 MiB, 3 iterations and parallelism 2. Length 12 to 128 characters. The number of simultaneous hashes is limited, because each uses 64 MiB.
- An unknown email costs the same time as a wrong password and gives the same error.
- Failed logins are limited per email and per address.
- A session token has 256 random bits. The database stores only its SHA-256 hash. Sessions end after 12 idle hours or 30 days, and on logout.
- Cookie: `__Host-session`, HttpOnly, Secure, SameSite=Lax. Cross-origin state changes are refused with Go's `http.CrossOriginProtection`.

## Google login

Authorisation code flow with PKCE, `state` and `nonce`. The ID token needs a valid signature, issuer, audience, expiry and nonce, and a verified email. An existing password account is linked only after logging in with the password, so that control of a matching Google address is not enough to take it over.

## Setup

While no platform admin exists, `cmd/admin` logs a one-time token at startup. `POST /api/v1/setup` needs it and creates the first tenant, its owner and the platform admin flag. A database lock lets only one request succeed.

## Configuration

`system_configs` belongs to the system tenant. Keys are declared in code with type, default, limits and a secret flag, and unknown keys are refused. Secrets use AES-256-GCM with a random nonce and the key name as additional data, so a value cannot be moved to another key. `MASTER_KEY` is 32 bytes in base64. The API never returns a secret, only whether it is set. Events name the changed key, never its value.

## Build order

1. Migrations and the admin role.
2. Password hashing and secret encryption.
3. Setup, login, logout, sessions.
4. Configuration store and API.
5. Google login.
6. Admin API for events, outbox, dead letters and jobs.
7. SvelteKit screens with a client generated from the contract.
8. AppSec review.
