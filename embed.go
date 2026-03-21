package webembed

import (
	"embed"
	"io/fs"
)

//go:embed web/dist
var embeddedFiles embed.FS

func Assets() (fs.FS, error) {
	return fs.Sub(embeddedFiles, "web/dist")
}

func HasAssets() bool {
	f, err := embeddedFiles.Open("web/dist/index.html")
	if err != nil {
		return false
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return false
	}
	return stat.Size() > 0
}
