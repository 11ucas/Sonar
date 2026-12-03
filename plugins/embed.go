package plugins

import "embed"

// BuiltinFS embeds all built-in WebView preview plugin bundles.
//
//go:embed code/* markdown/* media/* pdf/* table/* archive/*
var BuiltinFS embed.FS
