# discordless-go

Messages-only Go rewrite of `discordless`.

Current scope:

- MITM Discord HTTPS traffic with `goproxy`
- capture `GET /api/v*/channels/{channel_id}/messages`
- store messages, users, channels, guild ids, revisions, and attachment URLs in SQLite
- use `sqlc` for all database queries

Not implemented yet:

- websocket gateway capture
- media/blob downloading
- HTML or DCE exporters

## Run

```bash
go run ./cmd/discordless-proxy --listen :8080 --db ~/.local/share/discordless-go/archive.db
```

Then point Discord at the proxy and browse channels. Message history responses will be stored in SQLite.

## Regenerate sqlc code

```bash
sqlc generate
```
