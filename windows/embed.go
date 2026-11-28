package main

import (
	"embed"
	"io/fs"
)

// webroot/ is a copy of ../web made by build.sh (only webroot/.gitkeep is committed).
//
//go:embed all:webroot
var embedded embed.FS

func embeddedWeb() fs.FS {
	sub, _ := fs.Sub(embedded, "webroot")
	return sub
}

// version is set at build time: -ldflags "-X main.version=…"
var version = "dev"
