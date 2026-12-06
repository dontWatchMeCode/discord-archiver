# Discord Archiver

Messages-only Discord archiver in Go. Captures message history through a local proxy and stores it in SQLite.

## Run

```bash
go run ./cmd/discord-archiver serve --listen :8080 --db ~/.local/share/discord-archiver/archive.db
```

The proxy listens on `:8080`; the archive API and web UI listen on `:8888`. Change the API and UI port with `--api-listen`:

```bash
go run ./cmd/discord-archiver serve --listen :8080 --api-listen :8888
```

Point Discord at the proxy and browse channels. Discord only accepts the proxy certificate if the client trusts `ca.crt` from the database directory.

- [Capture scope](docs/capture-scope.md): what is captured, and what is not implemented yet.
- [Trust the root CA](docs/trust-ca.md): `ca.crt`/`ca.key` reuse rules and Linux trust commands.
- [Development](docs/development.md): sqlc, API and frontend workflow, make targets, NilAway.
