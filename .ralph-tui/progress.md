# Ralph Progress Log

This file tracks progress across iterations. Agents update this file
after each iteration and it's included in prompts for context.

## Codebase Patterns (Study These First)

*Add reusable patterns discovered during development here.*

- API response enrichment pattern: query primary rows first, bulk-load related records by collected IDs, build maps keyed by ID, then hydrate nested response fields so clients do not need extra joins.
- Huma OpenAPI error-doc pattern: when a handler can return a known non-200 status such as 404, declare it in `huma.Operation.Errors` so `/openapi.json` documents the response instead of only relying on runtime error returns.
- Cursor pagination pattern: fetch `limit + 1` rows ordered by `created_at DESC, id DESC`, trim to `limit`, and emit the last returned row's `created_at` and `id` as the next cursor so list and search endpoints share stable pagination semantics.
- Huma schema example pattern: use struct-tag `example:"..."` values on input/response fields, then verify generated `/openapi.json` against the emitted `schema.examples[0]` entries because Huma serializes examples as arrays in OpenAPI.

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

## 2026-03-21 - US-005
- Implemented `GET /messages/{message_id}` to return one message with its latest content snapshot, enriched author/attachment data, and channel/guild context, with a clear 404 when the message is missing.
- Extended SQL read queries for channel/guild lookups, reused message enrichment helpers across list/detail handlers, and expanded API tests to cover the new endpoint plus OpenAPI/docs verification.
- Files changed: `.ralph-tui/progress.md`, `db/query/archive.sql`, `internal/api/server.go`, `internal/api/server_test.go`, `internal/db/archive.sql.go`, `internal/db/querier.go`
- **Learnings:**
  - The list-message enrichment flow generalizes cleanly to single-message detail if the base row is normalized into a shared internal record shape before hydrating related data.
  - Huma will return runtime 404 errors correctly, but the generated OpenAPI needs `huma.Operation.Errors` populated to advertise that non-200 response in `/openapi.json`.
  - Verifying docs end-to-end is straightforward by starting the API, checking `/docs` for the Stoplight UI markup, and asserting the concrete path/response entries in `/openapi.json`.
---

## 2026-03-21 - US-006
- Implemented `GET /messages/search` with latest-content matching, optional `guild_id`/`channel_id`/date filters, cursor pagination, and per-result channel/guild context alongside the enriched message payload.
- Extended the SQL query layer with paginated search cursor support plus bulk channel/guild lookup helpers, then expanded API tests to cover search behavior, latest-version semantics, filters, OpenAPI schema/parameter docs, and blank-query validation.
- Files changed: `.ralph-tui/progress.md`, `db/query/archive.sql`, `internal/api/server.go`, `internal/api/server_test.go`, `internal/db/archive.sql.go`, `internal/db/querier.go`
- **Learnings:**
  - The channel-message pagination contract reuses cleanly for global search when the SQL filter block is combined with the same `created_at` + `id` cursor predicate and `limit + 1` fetch pattern.
  - Search results can follow the existing enrichment model by hydrating message author/attachments first and then bulk-loading channel/guild context for each result set rather than issuing per-row lookups.
  - Starting the real `api` command and fetching `/docs` plus `/openapi.json` is a quick end-to-end check that the Stoplight UI renders and that documented search parameters/response schemas match the registered handler.
---

## 2026-03-21 - US-008
- Expanded Huma documentation metadata across guild, channel, message, attachment, author, and search input/output models so the generated OpenAPI spec carries concrete field descriptions and examples that match the implemented archive API payloads.
- Strengthened docs verification by parsing `/openapi.json` in tests, asserting parameter/schema examples for the guild, channel, message history, single-message, and search surfaces, and manually checking the live `/docs` UI plus generated spec from the running `api` command.
- Files changed: `.ralph-tui/progress.md`, `internal/api/server.go`, `internal/api/server_test.go`
- **Learnings:**
  - Huma preserves field-level examples from `example` struct tags, but emits them into OpenAPI as `examples` arrays on parameter/property schemas rather than a singular `example` key.
  - Parsing `/openapi.json` as structured JSON catches documentation regressions more reliably than plain substring checks once examples and parameter metadata matter.
  - A lightweight real-server docs check can use a temporary archive DB, `go run ./cmd/discord-archiver api`, and simple `/docs` + `/openapi.json` fetches to validate both the UI shell and generated operation/schema content.
---
