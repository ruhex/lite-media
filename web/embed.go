package web

import "embed"

// FS embeds the entire static Web UI directly into the single LiteMedia binary.
//
//go:embed index.html styles locales js
var FS embed.FS
