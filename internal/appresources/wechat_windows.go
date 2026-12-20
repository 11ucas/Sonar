//go:build windows

package appresources

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// readWindowsRegistrySavePaths reads custom WeChat data locations recorded in
// the current user's registry. WeChat 3.x stores the parent folder in
// HKCU\Software\Tencent\WeChat\FileSavePath; newer builds may also write
// nearby values, all of which are checked best-effort.
func readWindowsRegistrySavePaths() []string {
	type keySpec struct {
		path string
		vals []string
	}
	specs := []keySpec{
		{path: "Software\\Tencent\\WeChat", vals: []string{"FileSavePath", "FileSavePathNew", "SavePath"}},
		{path: "Software\\Tencent\\Weixin", vals: []string{"FileSavePath", "FileSavePathNew", "SavePath"}},
		{path: "Software\\Tencent\\xwechat", vals: []string{"FileSavePath", "FileSavePathNew", "SavePath"}},
	}
	var out []string
	for _, spec := range specs {
		k, err := registry.OpenKey(registry.CURRENT_USER, spec.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		for _, name := range spec.vals {
			val, _, err := k.GetStringValue(name)
			if err != nil {
				continue
			}
			val = strings.TrimSpace(strings.Trim(val, "\"'\x00"))
			if val != "" {
				out = append(out, val)
			}
		}
		_ = k.Close()
	}
	return out
}
