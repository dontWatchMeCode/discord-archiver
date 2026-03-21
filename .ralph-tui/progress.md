# Ralph Progress Log

This file tracks progress across iterations. Agents update this file
after each iteration and it's included in prompts for context.

## Codebase Patterns (Study These First)

*Add reusable patterns discovered during development here.*

- `internal/api/server.go` uses `humago.New` with an `http.ServeMux`; Huma auto-serves `/openapi.json`, `/docs`, and schema routes, while response structs with a `Body` field serialize that field as the top-level JSON payload.

---

## 2026-03-21 - US-001
- Verified the Huma-based API bootstrap already exists: `cmd/discord-archiver/main.go` exposes the `api` command, `internal/api/server.go` opens the archive-backed handler, and Huma auto-generates the OpenAPI/docs endpoints.
- Updated `internal/api/server_test.go` to match Huma's actual response/documentation behavior so endpoint and docs verification now reflect the implemented handlers.
- Files changed: `.ralph-tui/progress.md`, `internal/api/server_test.go`
- **Learnings:**
  - Huma's `Body` response field becomes the full response body, so slice responses like guild/channel/message lists are returned as top-level arrays rather than `{\"body\": ...}` envelopes.
  - The default docs UI is Stoplight Elements; checking for `@stoplight/elements` and expected OpenAPI paths/schemas is a reliable verification strategy.
---
