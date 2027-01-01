package packaging

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPerfHotpathsTooling(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("perf-hotpaths.sh requires bash")
	}
	script, err := filepath.Abs("perf-hotpaths.sh")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(script); err != nil {
		t.Fatal(err)
	} else if info.Mode()&0o111 == 0 {
		t.Fatal("perf-hotpaths.sh is not executable")
	}
	baseline, err := filepath.Abs("perf-hotpaths.env")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(baseline)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"HOT_DIR10K_MAX_FDS=",
		"HOT_PDF_WARM_RSS_BASE_MIB=",
		"HOT_PDF_PREWARMED_READY_BASE_MS=",
		"HOT_LISTDIR_10K_ALLOCS_BASE=",
		"HOT_EXCEL_10K_ALLOCS_BASE=",
		"HOT_WORD_2000_ALLOCS_BASE=",
		"HOT_MOUNT_STAT_BASE_NS=",
	} {
		if !strings.Contains(string(data), key) {
			t.Fatalf("baseline missing %s", key)
		}
	}
	for _, extra := range []string{"perf-hotpaths-linux.env", "perf-hotpaths-windows.env", "perf-hotpaths-windows.ps1"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(baseline), extra)); err != nil {
			t.Fatalf("missing platform guardrail %s: %v", extra, err)
		}
	}
	out, err := exec.Command("bash", "-n", script).CombinedOutput()
	if err != nil {
		t.Fatalf("bash -n failed: %v: %s", err, out)
	}
}
