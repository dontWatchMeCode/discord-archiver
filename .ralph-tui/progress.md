# Ralph Progress Log

This file tracks progress across iterations. Agents update this file
after each iteration and it's included in prompts for context.

## Codebase Patterns (Study These First)

- **Huma API Framework**: Uses `github.com/danielgtaylor/huma/v2` for REST API with automatic OpenAPI generation. Register endpoints with `huma.Register(api, huma.Operation{...}, handler)`. Input structs use `path:"id"` and `query:"param"` tags. Response structs use `json:"field"` tags.
- **Cursor-based Pagination**: Uses `cursor_created_at` + `cursor_id` pair for deterministic pagination. SQL uses `WHERE (cursor IS NULL OR created_at < cursor OR (created_at = cursor AND id < cursor_id)) ORDER BY created_at DESC, id DESC`. API returns `next_cursor_*` fields only when more results exist.
- **Nullable SQL Types**: Use `sql.NullString`, `sql.NullInt64` from `database/sql` package. Convert to pointer for JSON with helper like `nullableString(value sql.NullString) *string`.
- **sqlc Generated Code**: SQL queries in `db/query/archive.sql` generate Go code in `internal/db/archive.sql.go`. Models in `internal/db/models.go`. Never edit generated files directly.

---

## [2026-03-21] - US-003
- **Status**: Already implemented and verified
- **What was verified**: Paginated channel message history endpoint at `GET /channels/{channel_id}/messages`
- **Files reviewed**: 
  - `internal/api/server.go` - API handler with cursor-based pagination
  - `internal/db/archive.sql.go` - SQL query `ListMessagesByChannelPaginated`
  - `internal/api/server_test.go` - Tests for pagination and OpenAPI docs
- **Acceptance Criteria Met**:
  - Read-only endpoint for channel-scoped message history ✅
  - Cursor-based pagination (not page numbers) ✅
  - Response includes `next_cursor_created_at` and `next_cursor_id` ✅
  - Message includes id, channel_id, guild_id, created_at, deleted_at, content, edited_timestamp ✅
  - Reverse-chronological order with stable tiebreaker (`ORDER BY created_at DESC, id DESC`) ✅
  - Uses latest message_versions row via subquery ✅
  - Documented in generated OpenAPI docs ✅
  - `go test ./...` passes ✅
  - `make nilaway` passes ✅
  - OpenAPI docs verified via `TestArchiveAPIDocs` test ✅
- **Learnings**:
  - Huma auto-generates OpenAPI specs from Go struct tags
  - Pagination uses N+1 query pattern (fetch limit+1 to detect hasMore)
  - Message content comes from latest `message_versions` row, not messages table
---

