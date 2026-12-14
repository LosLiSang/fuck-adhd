package webdist

import "embed"

// DistFS embeds the compiled React PWA assets under dist/.
//
//go:embed all:dist
var DistFS embed.FS
