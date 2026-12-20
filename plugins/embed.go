package plugins

import "embed"

// BuiltinFS embeds all built-in WebView preview plugin bundles and shared offline vendor assets.
//
//go:embed code/* markdown/* json/* media/* pdf/* table/* excel/* word/* archive/* vendor/*
var BuiltinFS embed.FS
