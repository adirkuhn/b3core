---
paths:
  - "**/*.svelte"
  - "**/*.ts"
---

# Svelte frontend

- Call the API only through the client generated from the OpenAPI contract. Never edit generated files.
- Keep TypeScript strict and avoid `any`.
- Avoid `{@html}`. If it is unavoidable, sanitise the content first.
- Allow only safe protocols in dynamic links.
- Never store tokens in `localStorage` or `sessionStorage`. Sessions use HttpOnly cookies.
- Never put secrets in `PUBLIC_` variables or client code.
- Hiding a control is not authorisation. The backend enforces every permission.
- Show the three probabilities (chart, theoretical, historical) separately. Never merge them into one number.
- Label delayed quotes as delayed.
