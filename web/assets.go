package web

import "embed"

// FS contains the embedded frontend assets.
//
//go:embed *.html *.css *.js
var FS embed.FS
