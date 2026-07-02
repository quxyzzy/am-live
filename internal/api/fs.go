package api

import (
	"embed"
	"io/fs"
)

func fsSub(root embed.FS, dir string) (fs.FS, error) {
	return fs.Sub(root, dir)
}
