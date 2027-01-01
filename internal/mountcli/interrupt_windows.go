//go:build windows

package mountcli

import "os"

func terminationSignals() []os.Signal { return []os.Signal{os.Interrupt} }
