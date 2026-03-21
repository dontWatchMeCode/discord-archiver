# Ralph Progress Log

This file tracks progress across iterations. Agents update this file
after each iteration and it's included in prompts for context.

## Codebase Patterns (Study These First)

- **sqlc parameter naming**: Use `sqlc.arg('name')` for required params and `sqlc.narg('name')` for nullable params in SQL queries. This generates proper Go types instead of `interface{}`.
- **Message version consistency**: All message queries join with `message_versions` using the same subquery pattern: `ORDER BY observed_at DESC, id DESC LIMIT 1` to get the latest version.
- **Cursor-based pagination**: Use `(created_at, id)` tuple for stable ordering. Cursor params: `cursor_created_at` (nullable timestamp) and `cursor_id` (nullable string).

---

## [2026-03-21] - US-002
- Verified existing guild and channel navigation endpoints meet all acceptance criteria
- Endpoints `/guilds` and `/channels` already implemented with proper OpenAPI documentation
- Response schemas include all required fields: id, name, icon_url for guilds; id, guild_id, name, type, topic for channels
- **Files reviewed:**
  - internal/api/server.go (existing handlers)
  - db/query/archive.sql (existing ListGuilds, ListChannels queries)
- **Learnings:**
  - Huma framework auto-generates OpenAPI schemas from Go struct types
  - Endpoints were already functional from US-007 implementation
---

## [2026-03-21] - US-007
- Added SQL queries for API read operations: ListGuilds, ListChannels, GetMessageByID, ListMessagesByChannelPaginated, SearchMessages
- Regenerated sqlc output in internal/db/
- Updated server.go to use sqlc queries instead of raw SQL for listGuilds and listChannels
- **Files changed:**
  - db/query/archive.sql (added new queries)
  - internal/db/archive.sql.go (regenerated)
  - internal/db/querier.go (regenerated)
  - internal/api/server.go (refactored handlers)
- **Learnings:**
  - sqlc generates `interface{}` types when using positional params (`?`) multiple times in the same query
  - Use `sqlc.arg()` / `sqlc.narg()` for proper type inference
  - SQLite's `?1` syntax allows reusing the same parameter value
---

