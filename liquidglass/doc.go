// Package liquidglass provides Liquid Glass components for MyGo desktop
// user interfaces: glass materials with real backdrop refraction, springy
// lens indicators, and accessible controls built on MyGo's public API.
//
// The package is designed to be used on its own, independent of any
// application: it imports only github.com/egoist/mygo/ui,
// github.com/egoist/mygo/ui/shader and github.com/egoist/mygo/plugins/glass.
//
//	lg := liquidglass.DefaultScope(c)
//	btn := liquidglass.Button(c, "Save", liquidglass.ButtonOptions{Scope: &lg, Prominent: true})
//	if btn.Clicked() {
//		// ...
//	}
package liquidglass
