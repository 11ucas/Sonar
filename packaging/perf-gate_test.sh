#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/packaging/perf-gate.sh"
BASELINE="$ROOT/packaging/perf-baseline.env"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmp="$(mktemp -d "${TMPDIR:-/tmp}/sonar-perf-gate-test.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT

expect_eq() {
  local desc="$1" want="$2" got="$3"
  [[ "$got" == "$want" ]] || fail "${desc}: got '${got}', want '${want}'"
}

# --- helper subcommands ----------------------------------------------------

expect_eq "median of odd samples" "5.00" "$("$SCRIPT" median 1 9 5)"
expect_eq "median of even samples" "2.50" "$("$SCRIPT" median 1 4 2 3)"

cat > "$tmp/startup.log" <<'EOF'
Sonar 0.4.0 (darwin/arm64) startup profile @ 2026-12-25T00:00:00+08:00
+     0ms  main.start
+   135ms  mygo.WhenReady
+   195ms  window.created             (dur=59.163ms)
+   213ms  ui.first_frame
+   322ms  tray.created               (dur=84.119ms)
EOF
expect_eq "parse first frame timing" "213" "$("$SCRIPT" parse-startup-log "$tmp/startup.log")"

if "$SCRIPT" parse-startup-log "$tmp/missing.log" >/dev/null 2>&1; then
  fail "parse-startup-log should fail for a missing file"
fi

# --- report evaluation -----------------------------------------------------

write_metrics() {
  local path="$1" cold="$2" rss="$3" binary="$4"
  cat > "$path" <<EOF
PERF_COLD_START_MS=$cold
PERF_COLD_START_SAMPLES="$cold $cold $cold"
PERF_IDLE_RSS_MIB=$rss
PERF_IDLE_RSS_SAMPLES="$rss $rss $rss"
PERF_BINARY_SIZE_MIB=$binary
PERF_BINARY_SIZE_BYTES=1048576
PERF_SAMPLE_COUNT=3
PERF_IDLE_RSS_WAIT_SECONDS=5
EOF
}

write_metrics "$tmp/pass.env" 213 132 45
GITHUB_STEP_SUMMARY="" "$SCRIPT" report --baseline "$BASELINE" --metrics "$tmp/pass.env" --out-dir "$tmp/pass" >/dev/null
pass_md="$(cat "$tmp/pass/report.md")"
case "$pass_md" in
  *"性能回归门禁：PASS"*) ;;
  *) fail "pass report missing PASS heading" ;;
esac
grep -q '| PASS |' "$tmp/pass/report.md" || fail "pass report missing per-metric PASS"
python3 - "$tmp/pass/report.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as fh:
    data = json.load(fh)
assert data["overall"] == "PASS", data
assert data["metrics"]["cold_start_ms"]["limit"] > 400, data
assert data["metrics"]["binary_size_mib"]["status"] == "PASS", data
PY

# WARN when a metric reaches 95% of its limit but does not exceed it.
# Idle RSS limit = 137 * 1.25 = 171.25 MiB; 165 MiB is ~96.4%.
write_metrics "$tmp/warn.env" 213 165 45
GITHUB_STEP_SUMMARY="" "$SCRIPT" report --baseline "$BASELINE" --metrics "$tmp/warn.env" --out-dir "$tmp/warn" >/dev/null
grep -q '性能回归门禁：WARN' "$tmp/warn/report.md" || fail "warn report missing WARN heading"
grep -q '| WARN |' "$tmp/warn/report.md" || fail "warn report missing per-metric WARN"

# FAIL exits non-zero and still writes the report and summary.
write_metrics "$tmp/fail.env" 500 132 45
summary="$tmp/summary.md"
if GITHUB_STEP_SUMMARY="$summary" "$SCRIPT" report --baseline "$BASELINE" --metrics "$tmp/fail.env" --out-dir "$tmp/fail" >/dev/null 2>&1; then
  fail "fail report should exit non-zero"
fi
grep -q '性能回归门禁：FAIL' "$tmp/fail/report.md" || fail "fail report missing FAIL heading"
grep -q '性能回归门禁：FAIL' "$summary" || fail "fail report was not appended to GITHUB_STEP_SUMMARY"

# --soft turns a threshold failure into a successful exit for local exploration.
GITHUB_STEP_SUMMARY="" "$SCRIPT" report --baseline "$BASELINE" --metrics "$tmp/fail.env" --out-dir "$tmp/soft" --soft >/dev/null

# Missing threshold value is a clear error, not a silent pass.
cp "$BASELINE" "$tmp/broken-baseline.env"
sed -i.bak '/^PERF_IDLE_RSS_BASE_MIB=/d' "$tmp/broken-baseline.env"
if GITHUB_STEP_SUMMARY="" "$SCRIPT" report --baseline "$tmp/broken-baseline.env" --metrics "$tmp/pass.env" --out-dir "$tmp/broken" >/dev/null 2>&1; then
  fail "broken baseline should fail"
fi

# --- full run path with a fake app binary ----------------------------------

cat > "$tmp/fake-sonar" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ -n "${XDG_DATA_HOME:-}" ]]; then
  logdir="$XDG_DATA_HOME/sonar"
else
  logdir="$HOME/.local/share/sonar"
fi
mkdir -p "$logdir"
cat > "$logdir/startup.log" <<'LOG'
Sonar fake startup profile
+     0ms  main.start
+   120ms  ui.first_frame
LOG
exec sleep 30
EOF
chmod +x "$tmp/fake-sonar"

GITHUB_STEP_SUMMARY="" "$SCRIPT" run \
  --baseline "$BASELINE" \
  --binary "$tmp/fake-sonar" \
  --samples 3 \
  --idle-wait 0 \
  --out-dir "$tmp/run" >/dev/null
grep -q 'PERF_COLD_START_MS=120.00' "$tmp/run/metrics.env" || fail "run did not record median cold start"
grep -q '性能回归门禁：PASS' "$tmp/run/report.md" || fail "run report missing PASS"
python3 - "$tmp/run/report.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as fh:
    data = json.load(fh)
assert data["overall"] == "PASS", data
assert data["metrics"]["cold_start_ms"]["samples"] == [120, 120, 120], data
PY

cat > "$tmp/fake-crash" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF
chmod +x "$tmp/fake-crash"
if GITHUB_STEP_SUMMARY="" "$SCRIPT" run --baseline "$BASELINE" --binary "$tmp/fake-crash" --samples 1 --idle-wait 0 --out-dir "$tmp/crash" >/dev/null 2>&1; then
  fail "run should fail when the app never reaches first frame"
fi

echo "ok"
