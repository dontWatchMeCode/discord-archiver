# Ralph Progress Log

This file tracks progress across iterations. Agents update this file
after each iteration and it's included in prompts for context.

## Codebase Patterns (Study These First)

*Add reusable patterns discovered during development here.*

- API response enrichment pattern: query primary rows first, bulk-load related records by collected IDs, build maps keyed by ID, then hydrate nested response fields so clients do not need extra joins.

---

## 2026-03-21 - US-004
- Implemented message response enrichment so each message can include nested author data and attachment metadata, including download state and a documented local archived-blob path strategy derived from the stored SHA-256.
- Tightened API tests to verify author/avatar fields, attachment media fields, OpenAPI schema contents, and docs UI rendering for the message endpoint.
- Files changed: `.ralph-tui/progress.md`, `internal/api/server.go`, `internal/api/server_test.go`
- **Learnings:**
  - Message list handlers already follow a reusable enrichment flow: fetch base message rows, then bulk-load authors and attachments and map them back onto each message.
  - Attachment blobs are stored under the media root as `sha256/<first-two-hex>/<full-sha256>`, so API payloads should expose that derived relative path instead of inventing a flat blob path.
  - The Huma-generated OpenAPI document is easy to verify by checking for response field names in `/openapi.json` alongside the docs UI HTML at `/docs`.
---
