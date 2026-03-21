.PHONY: check nilaway build

MODULE := github.com/dontWatchMeCode/discord-archiver

check:
	go test ./...
	$(MAKE) nilaway

nilaway:
	go tool nilaway -pretty-print=false -include-pkgs=$(MODULE) -exclude-test-files ./...

build: web/dist/index.html
	go build -o bin/discord-archiver ./cmd/discord-archiver

web/dist/index.html:
	cd web && bun run build
