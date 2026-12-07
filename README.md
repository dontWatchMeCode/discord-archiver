# Discord Archiver

Discord archiver in Go. Captures messages through a local proxy, stores records in SQLite, and saves downloaded media to disk.

![Discord Archiver showing the channel sidebar, archived test messages, and an image attachment](screenshots/channel-archive.png)

## Run

The Go binary embeds `web/dist`. The commands below require an existing frontend
build; `make build` currently fails on a fresh checkout.

```bash
go run ./cmd/discord-archiver serve --db ~/.local/share/discord-archiver/archive.db
```

The proxy listens on `127.0.0.1:8080`; the archive API and web UI listen on `127.0.0.1:8888`. Use `--api-listen` to change the API and UI address:

```bash
go run ./cmd/discord-archiver serve --api-listen 127.0.0.1:9999
```

Use `127.0.0.1:8080` as the proxy address. Discord only accepts the proxy certificate if the client trusts `ca.crt` from the database directory.

- [Capture scope](docs/capture-scope.md): what is captured, and what is not implemented yet.
- [Trust the root CA](docs/trust-ca.md): `ca.crt`/`ca.key` reuse rules and Linux trust commands.
- [Development](docs/development.md): sqlc, API and frontend workflow, make targets, NilAway.

## License

MIT, see [LICENSE](LICENSE).
