# Discord Archiver Frontend

This directory contains the Vue 3 frontend application for Discord Archiver.

## Tech Stack

- **Runtime**: [Bun](https://bun.sh/)
- **Framework**: [Vue 3](https://vuejs.org/)
- **Build Tool**: [Vite](https://vite.dev/)
- **Language**: TypeScript
- **API Client Generator**: [Orval](https://orval.dev/)

## Prerequisites

- [Bun](https://bun.sh/) installed globally

## Development

```bash
# Install dependencies
bun install

# Start development server (proxies /api to localhost:3001)
bun run dev

# Type checking
bun run typecheck

# Production build
bun run build

# Preview production build
bun run preview

# Generate the OpenAPI file and TypeScript API client
bun run generate:client
```

## Project Structure

```
web/
├── src/
│   ├── main.ts           # Application entry point
│   ├── App.vue           # Root Vue component
│   ├── vite-env.d.ts     # Vite type declarations
│   └── shared/
│       └── api/
│           └── generated/  # Orval-generated API client
├── index.html            # HTML entry point
├── package.json          # Dependencies and scripts
├── tsconfig.json         # TypeScript configuration
├── vite.config.ts        # Vite configuration
└── orval.config.ts       # Orval API client generator config
```

## API Client Generation

The frontend uses Orval to generate a typed TypeScript client from a locally generated
OpenAPI file.

Run generation:
```bash
bun run generate:client
```

This first runs `go run ../cmd/discord-archiver swagger --output ./openapi.json` and then
regenerates the client from `openapi.json`.

Generated code is committed to `src/shared/api/generated/`.

## Build Output

Production builds output to `web/dist/`. These assets are embedded into the Go binary for serving.
