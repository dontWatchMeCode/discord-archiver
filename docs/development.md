# Development

## Regenerate sqlc code

```bash
sqlc generate
```

## Developer Workflow

### Running the API and Frontend Together

The application consists of a Go API server and a Vue frontend. During development, you run them separately:

If you want the backend stack in one process, `serve` now starts the proxy, API server, embedded web UI, and media watcher together. For frontend development with Vite hot reload, keep using the separate API + Vite workflow below.

**1. Start the Go API server:**
```bash
go run ./cmd/discord-archiver api --listen :8888
```

The API server runs on port 8888 by default and serves:
- REST API endpoints at `/api/*`
- OpenAPI spec at `/api/openapi.json`
- API documentation UI at `/api/docs`

**2. In a separate terminal, start the frontend dev server:**
```bash
make frontend-dev
# or: cd web && bun run dev
```

The Vite dev server runs on port 5173 and proxies `/api/*` requests to the Go API at `localhost:8888`.

Access the development frontend at http://localhost:5173

### Regenerating the API Client

The frontend uses Orval to generate a typed TypeScript client from a locally generated
OpenAPI file.

**Generate the client:**
```bash
make frontend-generate
# or: cd web && bun run generate:client
```

This runs `go run ./cmd/discord-archiver swagger --output web/openapi.json` before Orval.

Generated code is output to `web/src/shared/api/generated/` and should be committed to the repository.

### Production Build

Production builds embed the frontend assets directly into the Go binary for single-binary deployment:

**1. Build the complete application:**
```bash
make build
```

This runs:
1. `cd web && bun run build` - Generate OpenAPI/client, typecheck, and Vite build (outputs to `web/dist/`)
2. `go build -o bin/discord-archiver ./cmd/discord-archiver` - Compile Go binary with embedded assets

**2. Run the production binary:**
```bash
./bin/discord-archiver api --listen :8888
```

The binary serves the embedded frontend for all non-API routes, with SPA fallback to `index.html`.

**How embedding works:**
- `embed.go` uses `//go:embed web/dist` to embed the Vite build output
- The `webembed` package provides `Assets()` and `HasAssets()` functions
- The API server serves embedded assets for non-API routes when available
- This allows graceful fallback when assets aren't embedded (dev without frontend build)

## Make Targets

The following make targets are available:

- `make check` - Run all quality checks (Go tests, NilAway, frontend typecheck, frontend build)
- `make build` - Build the complete application (frontend + Go binary) into `bin/discord-archiver`
- `make nilaway` - Run NilAway static analysis

### Frontend Targets

- `make frontend-build` - Build the Vue frontend (typecheck + Vite build)
- `make frontend-typecheck` - Run TypeScript type checking on the frontend
- `make frontend-generate` - Generate the OpenAPI file and TypeScript API client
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
