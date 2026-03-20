.PHONY: check nilaway

MODULE := github.com/dontWatchMeCode/discord-archiver

check:
	go test ./...
	$(MAKE) nilaway

nilaway:
	go tool nilaway -pretty-print=false -include-pkgs=$(MODULE) -exclude-test-files ./...
