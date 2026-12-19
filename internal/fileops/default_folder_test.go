package fileops

import (
	"runtime"
	"testing"
)

func TestCurrentDefaultFolderStatusSupportedOnDesktop(t *testing.T) {
	switch runtime.GOOS {
	case "darwin", "linux", "windows":
		st := CurrentDefaultFolderStatus()
		t.Logf("default folder status: %+v", st)
		if !st.Supported {
			t.Fatalf("default folder integration should be supported on %s: %+v", runtime.GOOS, st)
		}
	}
}

func TestEnsureOpenWithRegisteredNoopOnNonWindows(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows registration writes the user registry")
	}
	if err := EnsureOpenWithRegistered(); err != nil {
		t.Fatalf("EnsureOpenWithRegistered on %s: %v", runtime.GOOS, err)
	}
}
