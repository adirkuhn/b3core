# Phase 5: public API, accounts and hardening

## API keys

A user creates keys for programs. A key acts as its user, on the same endpoints as the browser and with the same tenant isolation.

- **Format:** `b3k_` and 43 random characters, sent as `Authorization: Bearer b3k_...`. It is shown once. The database holds its SHA-256 and the first 8 characters of the random part, to tell keys apart.
- **Access:** `read` allows only `GET`. `write` also allows creating suggestions and recording decisions and trades.
- **Lifetime:** 1 to 365 days, chosen at creation. A user has at most 10 keys that have not expired.
- **Revocation:** a user revokes their own keys. The owner of a tenant sees and revokes all keys of the tenant. Removing a user removes their keys.
- **What a key cannot do:** manage keys, users, passwords or sessions, or use the admin API. These need a login.

A request with an `Authorization` header never falls back to the session cookie. There is no CORS: keys belong on servers, not in web pages.

### B3 data

Programs may read prices: the user decided this on 2026-12-20. A platform admin can close them with the setting `api.market_data`. Then requests with a key to `/assets`, `/options` and `/suggestions` get `403 MARKET_DATA_DISABLED`, because their answers contain prices of B3. The journal and the calendar keep working, and the web application is not affected.

### Rate limit

`api.requests_per_minute`, 120 by default, counts all keys of a user together, so more keys do not give more requests. A browser session has a fixed limit of 600. Answers to keys carry `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset`. Beyond the limit the answer is `429 RATE_LIMITED` with `Retry-After`.

Each process counts in its own memory. With several API processes the real limit is a multiple. Floods of anonymous requests are for the reverse proxy to stop.

## Accounts

- The owner of a tenant lists, creates and removes its members. A new member gets an initial password from the owner. Owners cannot be removed.
- Every user changes their own password. That ends their other sessions, but keeps their keys.
- A platform admin lists tenants and creates one with its owner.

There is no open registration and no email, so nobody can reset a lost password alone.

## Contract

| Method and path | Who | Result |
|---|---|---|
| `GET`, `POST /api/v1/api-keys` | Session | Page of keys; new key with its token |
| `DELETE /api/v1/api-keys/{id}` | Session | 204 |
| `GET`, `POST /api/v1/users` | Session of an owner | Page of users; new member |
| `DELETE /api/v1/users/{id}` | Session of an owner | 204 |
| `PUT /api/v1/password` | Session | 204 |
| `GET`, `POST /api/v1/admin/tenants` | Platform admin | Page of tenants; new tenant |

The page `/docs` shows the part of the contract that keys can use. It is built from `api/openapi.yaml` and also offers it as `/openapi.json`.

## Events

`identity.api_key.created`, `identity.api_key.revoked`, `identity.user.removed`, `identity.user.password_changed`, and the existing `identity.user.created` and `tenancy.tenant.created`. None contains a token, a name or an email address.

## Row-level security

`api_keys` forces RLS by tenant and belongs to a user. The function `find_api_key` finds a key by its exact hash before the tenant is known, like `find_session`. Only the app role may call it. The app role may delete users only within its tenant, and a policy limits that to members.

## Acceptance criteria

1. A key reads the journal of its user, and neither that of a colleague nor of another tenant.
2. A `read` key cannot change anything. An expired or revoked key gets 401.
3. Prices stay closed to keys until a platform admin opens them.
4. The request after the limit gets 429, also when it uses another key of the same user.
5. A member cannot list, create or remove users, and cannot revoke keys of others.
6. After a password change other sessions are gone.
7. Tokens and passwords appear in no log, event or list.

## Security review

Reviewed on 2026-12-20 with the project checklist, over this phase and a search of the whole code base. No Critical, High or Medium finding is open. Accepted limits:

- An owner who adds a member learns whether an email address is already in use on the platform.
- Rate limits are per process, and anonymous requests have none except at login.
- Keys keep working after a password change. The page says so.

Not checked: the reverse proxy, TLS and the production database, because they do not exist yet.
