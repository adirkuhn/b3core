---
paths:
  - "**/openapi/**"
  - "**/*openapi*"
  - "**/infrastructure/http/**"
  - "**/*dto*.go"
---

# API contracts

- Agree the OpenAPI 3.1 contract before implementing the endpoint.
- Every request, response and error has a named schema with types, formats, limits, required fields and an example.
- Validate requests at the boundary and reject unknown fields. Contract tests check that real responses match the specification.
- Use one shared error schema. Never expose SQL, stack traces or internal details in it.
- Take tenant and user from the authenticated context, never from the request body or query.
- List endpoints are paginated with a maximum page size.
- Public routes live under `/api/v1`. A breaking change needs a new version.
- Regenerate the TypeScript client whenever the contract changes.
