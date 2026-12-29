package server

import "embed"

// webFS 是内嵌的前端静态资源。
//
//go:embed web/index.html web/app.js web/workspace.js web/diagnostics.js web/ui.js web/style.css
var webFS embed.FS
