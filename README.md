# discord-archiver

Messages-only Go Discord archiver.

Current scope:

- MITM Discord HTTPS traffic with `goproxy`
- capture `GET /api/v*/channels/{channel_id}/messages`
- capture Gateway `READY` events from Discord websocket traffic
- store messages, users, channels, guild ids, revisions, and attachment URLs in SQLite
- use `sqlc` for all database queries

Current guild metadata behavior intentionally follows the original Python project more closely:

- guild names come from `GET /api/v*/guilds/{guild_id}/profile`
- guild icons and authoritative guild/channel metadata come from Gateway `READY` payloads
- arbitrary REST JSON payloads are not treated as guild metadata sources

Not implemented yet:

- websocket gateway capture
- media/blob downloading
- HTML or DCE exporters

## Run

```bash
go run ./cmd/discord-archiver serve --listen :8080 --db ~/.local/share/discord-archiver/archive.db
```

Then point Discord at the proxy and browse channels. Message history responses will be stored in SQLite.

On first startup, the proxy also generates a local MITM root CA next to the database:

- `ca.crt`
- `ca.key`

If those files already exist, they are reused. If only one exists, startup fails so trust does not silently break.

You must trust `ca.crt` in the relevant client trust stores before Discord will accept the proxy certificate.

On Linux, that often means both the system trust store and the NSS database used by Chromium/Electron apps:

```bash
sudo cp ~/.local/share/discord-archiver/ca.crt /usr/local/share/ca-certificates/discord-archiver.crt
sudo update-ca-certificates
certutil -d sql:$HOME/.pki/nssdb -A -t "C,," -n discord-archiver -i ~/.local/share/discord-archiver/ca.crt
```

`certutil` is usually provided by `libnss3-tools`.

## Regenerate sqlc code

```bash
sqlc generate
```

## Make Targets

The following make targets are available:

- `make check` - Run all quality checks (Go tests, NilAway, frontend typecheck, frontend build)
- `make build` - Build the complete application (frontend + Go binary) into `bin/discord-archiver`
- `make nilaway` - Run NilAway static analysis

### Frontend Targets

- `make frontend-build` - Build the Vue frontend (typecheck + Vite build)
- `make frontend-typecheck` - Run TypeScript type checking on the frontend
- `make frontend-generate` - Generate TypeScript API client from OpenAPI spec (requires running API)
- `make frontend-dev` - Start the Vite development server

## Run NilAway

NilAway is tracked as a module tool dependency, so you can run it through `go tool`:

```bash
make nilaway
```

Equivalent command:

```bash
go tool nilaway -pretty-print=false -include-pkgs=github.com/dontWatchMeCode/discord-archiver -exclude-test-files ./...
```
