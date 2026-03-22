package webembed

import (
	"embed"
	"io/fs"
	"os"
)

//go:embed web/dist
var embeddedFiles embed.FS

func Assets() (fs.FS, error) {
	if localAssetsAvailable() {
		return os.DirFS("web/dist"), nil
	}

	return fs.Sub(embeddedFiles, "web/dist")
}

func HasAssets() bool {
	if localAssetsAvailable() {
		return true
	}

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

func localAssetsAvailable() bool {
	stat, err := os.Stat("web/dist/index.html")
	if err != nil {
		return false
	}

	return stat.Size() > 0
}
