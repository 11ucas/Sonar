package packaging

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func runPerfGateReport(t *testing.T, metrics string) (string, error) {
	t.Helper()
	script, err := filepath.Abs("perf-gate.sh")
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := filepath.Abs("perf-baseline.env")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	metricsPath := filepath.Join(dir, "metrics.env")
	if err := os.WriteFile(metricsPath, []byte(metrics), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "report")
	cmd := exec.Command("bash", script, "report", "--baseline", baseline, "--metrics", metricsPath, "--out-dir", outDir)
	cmd.Env = append(os.Environ(), "GITHUB_STEP_SUMMARY=")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Logf("perf-gate output: %s", out)
	}
	report, readErr := os.ReadFile(filepath.Join(outDir, "report.md"))
	if readErr != nil && err == nil {
		t.Fatal(readErr)
	}
	return string(report), err
}

func TestPerfGateScriptReport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("perf-gate.sh requires bash")
	}
	pass := `
PERF_COLD_START_MS=213
PERF_COLD_START_SAMPLES="210 213 220"
PERF_IDLE_RSS_MIB=132.2
PERF_IDLE_RSS_SAMPLES="131 132.2 133"
PERF_BINARY_SIZE_MIB=45.3
PERF_BINARY_SIZE_BYTES=47505666
PERF_SAMPLE_COUNT=3
PERF_IDLE_RSS_WAIT_SECONDS=5
`
	report, err := runPerfGateReport(t, pass)
	if err != nil {
		t.Fatalf("expected pass report, got error: %v", err)
	}
	for _, want := range []string{"性能回归门禁：PASS", "冷启动到首帧", "空闲 RSS", "发布二进制体积"} {
		if !strings.Contains(report, want) {
			t.Fatalf("report missing %q:\n%s", want, report)
		}
	}

	fail := strings.Replace(pass, "PERF_COLD_START_MS=213", "PERF_COLD_START_MS=900", 1)
	report, err = runPerfGateReport(t, fail)
	if err == nil {
		t.Fatal("expected threshold failure to exit non-zero")
	}
	if !strings.Contains(report, "性能回归门禁：FAIL") {
		t.Fatalf("failure report missing FAIL heading:\n%s", report)
	}
	t.Logf("failure report:\n%s", report)
}
