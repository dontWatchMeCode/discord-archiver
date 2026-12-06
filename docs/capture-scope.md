# Capture Scope

Current scope:

- MITM Discord HTTPS traffic with `goproxy`
- capture `GET /api/v*/channels/{channel_id}/messages`
- capture Gateway `READY` events from Discord websocket traffic
- store messages, users, channels, guild ids, revisions, and attachment URLs in SQLite
- download attachments, link preview images, guild icons, and user avatars to disk
- use `sqlc` for all database queries

Current guild metadata behavior intentionally follows the original Python project more closely:

- guild names come from `GET /api/v*/guilds/{guild_id}/profile`
- guild icons and authoritative guild/channel metadata come from Gateway `READY` payloads
- arbitrary REST JSON payloads are not treated as guild metadata sources

Not implemented yet:

- HTML or DCE exporters
