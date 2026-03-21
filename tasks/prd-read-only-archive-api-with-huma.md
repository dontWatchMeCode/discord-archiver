[PRD]
# PRD: Read-Only Archive API with Huma and Auto-Generated Swagger

## Overview
Add a read-only HTTP API to `discord-archiver` using `github.com/danielgtaylor/huma` on top of the existing SQLite/sqlc-backed archive model. The API must expose the archive data needed to render guilds, channels, messages, authors, and attachments/media, plus a global message search endpoint. Channel message history endpoints must use pagination.

This API is intended to power a frontend or other read-only client without requiring direct database access or knowledge of the current schema in `internal/archive/schema.sql`.

Relevant existing code and data sources:
- `cmd/discord-archiver/main.go` - current CLI entrypoints and server startup patterns
- `internal/archive/archive.go` - archive/database bootstrap
- `internal/archive/schema.sql` - canonical SQLite schema
- `internal/db/models.go` - sqlc-generated record types
- `internal/db/archive.sql.go` - current generated queries
- `internal/db/querier.go` - existing query interface
- `internal/media/fetch.go` - current media storage/download flow

## Goals
- Expose archive data through a documented read-only HTTP API built with `huma`.
- Reuse the current database/model setup instead of introducing a parallel persistence layer.
- Return enough structured data for clients to render guild lists, channel lists, message history, authors, and attachments/media.
- Support cursor-based pagination for channel message history.
- Support cross-archive content search with guild, channel, and date filters.
- Auto-generate OpenAPI/Swagger docs from the API definitions and ensure the docs render correctly.
- Keep authentication out of scope for the first version.

## Quality Gates

These commands must pass for every user story:
- `go test ./...` - automated test suite
- `make nilaway` - repository static analysis/lint gate

Equivalent repo-wide validation may also be run as:
- `make check`

For API/documentation stories, also include:
- Start the API server and verify the generated Swagger/OpenAPI docs render correctly in the docs UI
- Verify the documented schemas and operations match the implemented handlers

## User Stories

### US-001: Add API server bootstrap with Huma
**Description:** As a developer, I want a dedicated API server entrypoint using `huma` so that the archive can be queried through a documented HTTP interface.

**Acceptance Criteria:**
- [ ] Add `huma` as a dependency in `go.mod`
- [ ] Introduce API server bootstrap code that opens the existing archive via `internal/archive`
- [ ] Register API routes through `huma` so OpenAPI generation is automatic
- [ ] Preserve the existing proxy/media commands in `cmd/discord-archiver/main.go`
- [ ] Define how the API server is started from the CLI, either as a new command or as an explicit mode on an existing command
- [ ] The API server starts without requiring schema changes unrelated to API support

### US-002: Expose guild and channel navigation endpoints
**Description:** As an API consumer, I want to list guilds and channels so that I can build archive navigation from the stored data.

**Acceptance Criteria:**
- [ ] Provide a read-only endpoint that returns guilds from the `guilds` table
- [ ] Provide a read-only endpoint that returns channels, with support for filtering by `guild_id`
- [ ] Guild responses include at least `id`, `name`, and `icon_url`
- [ ] Channel responses include at least `id`, `guild_id`, `name`, `type`, and `topic`
- [ ] Endpoints are documented in generated OpenAPI docs with explicit response schemas

### US-003: Expose paginated channel message history
**Description:** As an API consumer, I want paginated message history for a channel so that I can render long archives efficiently.

**Acceptance Criteria:**
- [ ] Provide a read-only endpoint for channel-scoped message history
- [ ] The endpoint uses cursor-based pagination rather than page-number pagination
- [ ] The response includes cursors or pagination fields needed to continue browsing history
- [ ] Each message item includes message identifiers, channel/guild identifiers, created timestamps, deletion state, latest content, and edited timestamp if present
- [ ] The endpoint returns messages in deterministic reverse-chronological order by `created_at` with a stable tiebreaker
- [ ] The endpoint uses the latest `message_versions` row per message for displayed content
- [ ] The endpoint is documented in generated OpenAPI docs

### US-004: Include author and attachment data in message responses
**Description:** As an API consumer, I want message responses to include author and attachment/media data so that I can fully render archived messages.

**Acceptance Criteria:**
- [ ] Message payloads include author data from `users` when `author_id` is present
- [ ] Author data includes at least `id`, `username`, `global_name`, `avatar_url`, and `is_bot`
- [ ] Message payloads include attachments from `attachments`
- [ ] Each attachment includes at least `id`, `url`, `canonical_url`, `proxy_url`, `filename`, `content_type`, `sha256`, and download state fields when available
- [ ] Attachment payloads include a client-consumable media URL or path strategy for archived blobs when the file has been downloaded
- [ ] The client does not need to make undocumented joins across tables to render a message

### US-005: Expose single-message detail endpoint
**Description:** As an API consumer, I want to fetch a single message with its context so that I can support deep links and focused message views.

**Acceptance Criteria:**
- [ ] Provide a read-only endpoint to retrieve a single message by message ID
- [ ] The response includes the message, latest content version, author data, attachments, and channel/guild context
- [ ] The endpoint returns a clear not-found response when the message does not exist
- [ ] The endpoint is represented in generated OpenAPI docs

### US-006: Expose global message search endpoint
**Description:** As an API consumer, I want to search message content across the archive with basic filters so that I can find relevant conversations.

**Acceptance Criteria:**
- [ ] Provide a read-only endpoint that searches message content across all archived messages
- [ ] Search operates on the latest stored message content per message
- [ ] Search supports filtering by `guild_id`
- [ ] Search supports filtering by `channel_id`
- [ ] Search supports filtering by date range based on message creation time
- [ ] Search results are paginated
- [ ] Search results include message data plus channel and guild context
- [ ] Search query parameters and response schemas are documented in generated OpenAPI docs

### US-007: Add repository query layer support for API reads
**Description:** As a developer, I want sqlc-backed read queries for the API so that handlers can retrieve archive data through explicit, testable data access methods.

**Acceptance Criteria:**
- [ ] Add SQL queries for guild listing, channel listing, single-message detail, paginated channel history, and search
- [ ] Regenerate sqlc output so new queries appear in `internal/db/archive.sql.go`, `internal/db/models.go`, and `internal/db/querier.go` as needed
- [ ] Query shapes align with API response requirements without relying on raw SQL in handlers
- [ ] Message-history and search queries handle the latest message version consistently

### US-008: Generate and verify Swagger/OpenAPI docs
**Description:** As a developer, I want generated Swagger/OpenAPI docs so that API consumers can discover and integrate with the archive API quickly.

**Acceptance Criteria:**
- [ ] OpenAPI output is generated from `huma` route and schema definitions
- [ ] Swagger/OpenAPI docs include the guild, channel, message history, single-message, and search endpoints
- [ ] Request parameters and response payloads are fully described in the generated spec
- [ ] The docs UI renders correctly when the API server is running
- [ ] The documented example shapes match the implemented API behavior

## Functional Requirements
- FR-1: The system must add a read-only HTTP API using `huma`.
- FR-2: The system must reuse the current SQLite archive opened by `internal/archive.Open`.
- FR-3: The system must continue using sqlc-generated queries for database access.
- FR-4: The system must provide a guild-list endpoint backed by the `guilds` table.
- FR-5: The system must provide a channel-list endpoint backed by the `channels` table.
- FR-6: The system must provide a channel message-history endpoint.
- FR-7: The channel message-history endpoint must use cursor-based pagination.
- FR-8: The cursor scheme must be based on a stable ordering key derived from `messages.created_at` and message ID.
- FR-9: Message-history responses must use the latest row in `message_versions` for displayed content.
- FR-10: Message-history responses must include attachment data from `attachments`.
- FR-11: Message-history responses must include author data from `users` when present.
- FR-12: The system must provide a single-message endpoint by message ID.
- FR-13: The single-message endpoint must include guild and channel context.
- FR-14: The system must provide a global message-content search endpoint.
- FR-15: The search endpoint must support filtering by guild ID.
- FR-16: The search endpoint must support filtering by channel ID.
- FR-17: The search endpoint must support filtering by message creation date range.
- FR-18: The search endpoint must return paginated results.
- FR-19: Search results must include enough context to display the matching message in its guild/channel location.
- FR-20: The API must remain read-only; it must not create, update, or delete archive records.
- FR-21: API request/response models must be explicitly defined so they appear correctly in generated OpenAPI output.
- FR-22: Swagger/OpenAPI docs must be generated automatically from the `huma` API registration.
- FR-23: The generated docs must render correctly in a browser-accessible docs UI.
- FR-24: The API must expose enough attachment/media information for clients to render or link archived media when available.

## Non-Goals
- Adding authentication or authorization in this version
- Modifying the ingest pipeline in `internal/ingest` beyond what is needed to read existing data
- Replacing sqlc with another data access approach
- Reworking the archive schema outside of API-read needs
- Implementing message edit-history browsing as a separate end-user feature
- Adding write/update/delete API endpoints
- Implementing fuzzy search, ranking, semantic search, or snippet highlighting
- Building the frontend itself

## Technical Considerations
- The current repo has no existing public API server; only the proxy server exists today in `internal/proxy/server.go`, so API bootstrap must be introduced explicitly.
- The current schema already contains the core entities needed for the API: `guilds`, `channels`, `users`, `messages`, `message_versions`, `attachments`, `guild_icons`, and `user_avatars` in `internal/archive/schema.sql`.
- Existing generated queries support only a small part of the needed read surface, such as `GetLatestMessagesByChannel` in `internal/db/archive.sql.go`; new read queries will be required.
- Search likely needs a practical v1 implementation over SQLite using the current schema. The PRD does not require introducing FTS unless needed during implementation.
- Media responses should account for the current download model in `internal/media/fetch.go`, where downloaded files are keyed by `sha256`; the API should define a stable client-facing media URL/path contract instead of exposing storage internals directly.
- API response models should be separate from raw sqlc row structs where necessary so the OpenAPI schema remains stable and consumer-friendly.
- The CLI should follow the conventions already used in `cmd/discord-archiver/main.go` for flags, startup, and shutdown behavior.

## Success Metrics
- A client can render guild navigation, channel navigation, and paginated channel history using only the documented API.
- A client can render authors and attachments/media for archived messages without direct database access.
- A client can search message content across the archive with guild, channel, and date filters.
- Generated Swagger/OpenAPI docs are available automatically and render correctly while the API server is running.
- The API implementation passes `go test ./...` and `make nilaway`.

## Open Questions
- Should the API be started as a new CLI command such as `api`, or should it be added to the existing `serve` workflow alongside the proxy/media watcher?
- What exact client-facing URL format should be used for downloaded media blobs derived from `attachments.sha256`?
- Should search default to newest-first ordering, or should it preserve another deterministic order?
- Should the first version expose guild icon and user avatar download-state details, or only the resolved `icon_url` / `avatar_url` fields already present on guild/user records?
- Should deleted messages remain visible by default in history/search responses when `deleted_at` is set, or should that be controlled by an explicit filter?
[/PRD]
