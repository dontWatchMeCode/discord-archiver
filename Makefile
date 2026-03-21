.PHONY: check nilaway build frontend-build frontend-typecheck frontend-generate frontend-dev

MODULE := github.com/dontWatchMeCode/discord-archiver

check:
	go test ./...
	$(MAKE) nilaway
	$(MAKE) frontend-typecheck
	$(MAKE) frontend-build

nilaway:
	go tool nilaway -pretty-print=false -include-pkgs=$(MODULE) -exclude-test-files ./...

build: frontend-build
	go build -o bin/discord-archiver ./cmd/discord-archiver

frontend-build:
	cd web && bun run build

frontend-typecheck:
	cd web && bun run typecheck

frontend-generate:
	cd web && bun run generate:client

frontend-dev:
	cd web && bun run dev
