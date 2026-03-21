[PRD]
# PRD: Embedded Vue Frontend with Generated TypeScript API Client

## Overview
Add a Vue frontend to `discord-archiver` as a top-level `web/` application built with Vite, Bun, Tailwind CSS, and DaisyUI, compiled to static assets, and embedded into the Go binary for HTTP serving. The same project should also generate and commit a typed TypeScript API client from the Go API's OpenAPI definition exposed at `/api/openapi.json`.

This feature solves two integration problems in the current repo:

- There is no frontend workspace or production asset pipeline today.
- The Go API already exposes a documented OpenAPI contract, but frontend consumers do not yet have a generated, typed client.

The end state is a single deployable Go binary that serves both the API and the embedded SPA, with API routes namespaced under `/api/*`, docs available at `/api/docs`, and frontend code consuming a generated Orval client derived from the live OpenAPI definition.

## Goals
- Add a top-level `web/` Vue application that builds to static assets with Vite and Bun.
- Use Tailwind CSS and DaisyUI as the frontend styling foundation.
- Embed built frontend assets into the Go binary and serve them over HTTP.
- Serve the SPA at `/` with history fallback for client-side routing.
- Expose API routes under `/api/*` to avoid route conflicts with the SPA.
- Expose the canonical OpenAPI definition at `/api/openapi.json`.
- Expose the API docs UI at `/api/docs`.
- Generate a typed TypeScript client with Orval from the Go API's live OpenAPI definition.
- Commit generated client code so the repo remains reproducible for agents and developers.
- Add root-level `Makefile` convenience targets for frontend build and client generation workflows.
- Expand `make check` to include frontend validation once `web/` exists.
- Add a repeatable build workflow that validates both Go and frontend code.

## Quality Gates

These commands must pass for every user story:
- `make check` - Repository validation including Go checks and, once `web/` exists, frontend validation
- `go test ./...` - Go automated test suite
- `make nilaway` - Go static analysis/lint gate
- `bun --cwd web run typecheck` - Frontend TypeScript validation once `web/` exists
- `bun --cwd web run build` - Frontend production build once `web/` exists

For UI stories:
- No browser verification is required; automated checks are sufficient

## User Stories

### US-001: Create Bun-based frontend workspace in `web/`
**Description:** As a developer, I want a dedicated Vue/Vite frontend workspace in this repo so that the UI can be built and maintained alongside the Go backend.

**Acceptance Criteria:**
- [ ] Add a top-level `web/` directory for the frontend application
- [ ] Add Vue 3, Vite, TypeScript, and Bun project configuration under `web/`
- [ ] Add `bun.lock` as the canonical committed frontend lockfile
- [ ] Add package scripts for development, build, typecheck, and client generation
- [ ] Add `.gitignore` entries appropriate for frontend dependencies and build output
- [ ] The frontend workspace structure is documented or self-explanatory for future contributors

### US-002: Add Tailwind CSS and DaisyUI foundation
**Description:** As a frontend developer, I want Tailwind CSS and DaisyUI configured so that the frontend has a consistent utility and component styling system.

**Acceptance Criteria:**
- [ ] Add Tailwind CSS configuration to the `web/` app
- [ ] Add DaisyUI configuration and register it with Tailwind
- [ ] Ensure the frontend build processes Tailwind styles correctly
- [ ] Add a global stylesheet entrypoint that includes Tailwind layers
- [ ] Confirm the Vue app can render at least one DaisyUI-styled component in the initial shell

### US-003: Namespace HTTP API under `/api`
**Description:** As a frontend developer, I want API routes under `/api/*` so that SPA routes can safely use `/` without colliding with backend endpoints.

**Acceptance Criteria:**
- [ ] Mount or move existing API endpoints from top-level paths to `/api/*`
- [ ] Preserve the existing endpoint surface and semantics after namespacing
- [ ] Ensure API docs remain accessible for the generated OpenAPI workflow
- [ ] Update any route tests to validate the `/api/*` paths
- [ ] Ensure the root path no longer conflicts with API route registration

### US-004: Keep OpenAPI docs available under `/api`
**Description:** As a frontend developer, I want the Go API to expose a stable OpenAPI document and docs UI under `/api` so that the frontend client can be generated automatically and the API can still be inspected manually.

**Acceptance Criteria:**
- [ ] The running Go API exposes the canonical OpenAPI document at `/api/openapi.json`
- [ ] The docs UI is reachable at `/api/docs`
- [ ] Generated OpenAPI output reflects the `/api/*` route namespace
- [ ] Existing API schema and operation coverage remain intact after route changes

### US-005: Generate TypeScript client with Orval
**Description:** As a frontend developer, I want a generated typed client from the Go OpenAPI spec so that frontend API usage stays synchronized with the backend contract.

**Acceptance Criteria:**
- [ ] Add Orval configuration under `web/`
- [ ] Configure generation from the live Go API endpoint at `/api/openapi.json`
- [ ] Generate client code into `web/src/shared/api/generated/`
- [ ] Commit generated client files to the repository
- [ ] Provide a Bun script that regenerates the client deterministically
- [ ] Generated client output is usable by the Vue app without manual edits

### US-006: Add frontend API integration layer
**Description:** As a frontend developer, I want a shared API integration layer around the generated client so that Vue features can call the backend consistently.

**Acceptance Criteria:**
- [ ] Add a shared frontend API module that imports the generated Orval output
- [ ] Configure the client to target the same-origin `/api` base path in production
- [ ] Support local development against the Go API without changing generated files manually
- [ ] Keep handwritten API wrapper logic separate from generated code

### US-007: Build and embed frontend assets into Go
**Description:** As an operator, I want the Vue app embedded into the Go binary so that a single binary can serve the production frontend and API.

**Acceptance Criteria:**
- [ ] Configure Vite production output to a deterministic build directory such as `web/dist`
- [ ] Add a Go package using `go:embed` to include built frontend assets
- [ ] Ensure the Go binary can serve embedded assets when they are available
- [ ] Document or script the required build order so embedded assets are present before release steps
- [ ] The embedded asset approach does not require runtime access to external static files

### US-008: Serve embedded SPA and static assets from Go
**Description:** As a user, I want the Go server to serve the embedded frontend so that I can open the app directly from the binary.

**Acceptance Criteria:**
- [ ] Serve built frontend assets from embedded files over HTTP
- [ ] Serve `index.html` for SPA routes that are not API routes or static asset requests
- [ ] Return static assets directly when the requested embedded file exists
- [ ] Preserve normal 404 behavior for unknown API routes under `/api/*`
- [ ] Ensure frontend serving is integrated into the API server startup path

### US-009: Add root-level convenience commands
**Description:** As a developer, I want root-level make targets for frontend workflows so that common build and generation tasks are easy to discover and run from the repository root.

**Acceptance Criteria:**
- [ ] Add root `Makefile` targets for at least frontend build and client generation
- [ ] Root make targets delegate to the Bun-based frontend commands rather than duplicating logic
- [ ] Add or update `make check` so it includes frontend typecheck and build once `web/` exists
- [ ] New make targets are documented for contributors

### US-010: Add developer workflow for frontend and API
**Description:** As a developer, I want a repeatable local workflow so that I can run the Go API, generate the client, and build the frontend consistently.

**Acceptance Criteria:**
- [ ] Add frontend scripts for `dev`, `build`, `typecheck`, and `generate:client`
- [ ] Add repository-level documentation describing how to run the Go API and frontend together
- [ ] Document how to regenerate the client from `/api/openapi.json`
- [ ] Document how production assets are embedded into the Go binary
- [ ] Ensure the recommended workflow aligns with the repo's existing CLI/server conventions in `cmd/discord-archiver/main.go`

### US-011: Add initial frontend application shell
**Description:** As a user, I want the embedded app to load a minimal Vue shell so that the frontend serving path is validated end-to-end.

**Acceptance Criteria:**
- [ ] Add a minimal Vue app entrypoint, router, and application shell in `web/src/`
- [ ] The production build produces an `index.html` and asset bundle consumable by Go embedding
- [ ] The root route `/` returns the frontend application instead of API docs
- [ ] The app can import and compile against the generated client code
- [ ] The initial shell uses Tailwind CSS and DaisyUI styling

### US-012: Define missing-asset fallback behavior
**Description:** As a developer, I want explicit fallback behavior when embedded frontend assets are not available so that local development can continue without forcing a full production asset build first.

**Acceptance Criteria:**
- [ ] The server serves a clear placeholder HTML page when embedded frontend assets are missing
- [ ] The placeholder explicitly states that frontend assets have not been built or embedded
- [ ] Fallback behavior does not break `/api/*`, `/api/openapi.json`, or `/api/docs`
- [ ] Fallback behavior is clearly limited to development-oriented use and does not silently masquerade as a successful production embed
- [ ] The chosen behavior is testable and reflected in server startup or serving logic

## Functional Requirements
- FR-1: The system must add a top-level `web/` directory containing a Vue 3 + Vite + TypeScript application managed with Bun.
- FR-2: The system must commit `bun.lock` as the canonical frontend lockfile.
- FR-3: The system must configure Tailwind CSS and DaisyUI in the frontend workspace.
- FR-4: The system must preserve the current Go backend repository layout outside the new frontend integration.
- FR-5: The system must expose backend API routes under `/api/*`.
- FR-6: The system must avoid route collisions between SPA paths and API endpoints.
- FR-7: The system must expose the canonical OpenAPI JSON at `/api/openapi.json`.
- FR-8: The system must expose the API docs UI at `/api/docs`.
- FR-9: The system must continue generating OpenAPI output from the Go API implementation.
- FR-10: The frontend must generate a TypeScript API client using Orval from the live OpenAPI endpoint.
- FR-11: Generated client code must be written to `web/src/shared/api/generated/`.
- FR-12: Generated client code must be committed to version control.
- FR-13: The frontend must keep handwritten API wrapper code separate from generated files.
- FR-14: The frontend production build must emit static assets into a deterministic output directory.
- FR-15: The Go backend must embed the built frontend assets using `go:embed`.
- FR-16: The Go backend must serve embedded static assets over HTTP.
- FR-17: The Go backend must return `index.html` for valid SPA navigation requests outside `/api/*`.
- FR-18: The Go backend must preserve normal API status behavior for API requests, including 404s for unknown API routes.
- FR-19: The root application URL `/` must render the frontend application in production.
- FR-20: The system must support same-origin frontend-to-API requests in production without requiring CORS for the embedded app path.
- FR-21: The repository must provide Bun-based frontend scripts for development, build, typecheck, and client generation.
- FR-22: The repository must provide root-level make targets for common frontend workflows.
- FR-23: `make check` must include frontend `typecheck` and `build` once `web/` exists.
- FR-24: The repository documentation must describe local development, client generation, and production embedding steps.
- FR-25: The integrated project must satisfy existing Go quality gates and the new frontend build/typecheck gates.
- FR-26: The system must define development-oriented fallback behavior when embedded frontend assets are unavailable.
- FR-27: Missing embedded frontend assets must produce a clear placeholder page rather than a silent or ambiguous fallback.

## Non-Goals
- Building the full archive UI for guilds, channels, messages, and search in this feature
- Adding authentication or authorization
- Introducing SSR or server-side rendering for Vue
- Splitting the frontend into a separate deployment artifact or separate repo
- Adding browser-based verification requirements
- Replacing Huma, Vite, Bun, Tailwind, DaisyUI, or the existing Go server startup model
- Generating the TypeScript client from a manually maintained static spec file as the primary source of truth

## Technical Considerations
- The current API is implemented in `internal/api/server.go` and currently registers top-level routes such as `/guilds`, `/channels`, and `/messages/search`; this feature should refactor or mount these under `/api/*`.
- The current CLI entrypoint in `cmd/discord-archiver/main.go` already has a dedicated `api` command and should remain the main startup path for the integrated server.
- The repo currently has no frontend toolchain; introducing `web/` adds the first Bun-based frontend workspace.
- The frontend should use Tailwind CSS and DaisyUI as the default styling foundation rather than ad hoc CSS only.
- The embedded file server should distinguish among:
  - API requests under `/api/*`
  - existing embedded asset file requests
  - SPA route fallbacks that should receive `index.html`
- The current API docs redirect root `/` to `/docs`; that behavior will need to change once the SPA is served at `/`.
- Orval should use `/api/openapi.json` as the canonical live generation endpoint.
- The docs UI should move to `/api/docs`.
- If frontend development uses a separate Vite dev server, it should proxy `/api/*` to the Go API rather than relying on CORS.
- Because missing embedded assets should allow a development-oriented fallback, the implementation should clearly separate dev fallback behavior from production expectations to avoid ambiguous release behavior.
- The placeholder fallback page should be explicit enough that developers can immediately understand how to build/embed the frontend assets.

## Success Metrics
- A production Go binary can serve both the API and the Vue SPA without external static files.
- The repo contains a committed, generated TypeScript client synchronized with the live OpenAPI contract.
- Frontend build and typecheck pass in local validation alongside existing Go checks.
- `make check` passes only when both Go and frontend validations pass once `web/` exists.
- Opening `/` in the running server loads the frontend application successfully when assets are embedded.
- API requests under `/api/*` continue to behave correctly after namespacing.
- The initial frontend shell renders successfully using Tailwind CSS and DaisyUI.
- Developers can regenerate the client and trigger frontend build flows from the repo root using make targets.
- When assets are missing in development-oriented scenarios, opening `/` shows a clear placeholder page instead of an ambiguous failure.

## Open Questions
- None currently.
[/PRD]
