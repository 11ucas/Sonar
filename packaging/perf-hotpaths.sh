#!/usr/bin/env bash
# Hot-path performance guardrails for Sonar.
#
# Complements perf-gate.sh (cold start / idle RSS / binary size) with the
# hotspots fixed for v1.0:
#   - launching into a 10k-file directory: first frame, directory load, open FDs
#   - PDF preview cold/warm RSS, background prewarm latency and prewarmed open time
#   - Go benchmark guards: ListDir 10k, Excel lazy parse, Word parse, dense PDF
#     PageText, 200k search, Mount VFS, WebDAV/S3/SMB/SSH, local hash/copy,
#     native audio decode/stream and video range streaming.
#
# Usage: ./packaging/perf-hotpaths.sh run [--binary PATH] [--out-dir DIR]
#                                        [--baseline FILE] [--app-only]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BASELINE="$ROOT/packaging/perf-hotpaths.env"
BINARY=""
OUT_DIR="$ROOT/perf-hotpaths-report"
APP_ONLY=0

usage() {
  cat <<'EOF'
Usage: ./packaging/perf-hotpaths.sh run [--binary PATH] [--out-dir DIR]
                                       [--baseline FILE] [--app-only]

  --app-only   Skip Go benchmark guards (for VMs without a Go toolchain).

Environment:
  GITHUB_STEP_SUMMARY  report.md is appended when set.
EOF
}

die() { echo "perf-hotpaths: $*" >&2; exit 1; }

cmd="${1:-}"
[[ $# -gt 0 ]] && shift
case "$cmd" in
  run) ;;
  -h|--help|help|'') usage; exit 0 ;;
  *) die "unknown command: $cmd" ;;
esac

while [[ $# -gt 0 ]]; do
  case "$1" in
    --binary) BINARY="${2:?--binary needs a value}"; shift 2 ;;
    --out-dir) OUT_DIR="${2:?--out-dir needs a value}"; shift 2 ;;
    --baseline) BASELINE="${2:?--baseline needs a value}"; shift 2 ;;
    --app-only) APP_ONLY=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done

[[ -f "$BASELINE" ]] || die "baseline not found: $BASELINE"
# shellcheck disable=SC1090
source "$BASELINE"
# shellcheck disable=SC1091
source "$ROOT/packaging/go-build-flags.env"
mkdir -p "$OUT_DIR"

if [[ -z "$BINARY" ]]; then
  echo "==> Building release binary..."
  CGO_ENABLED=0 make -C "$ROOT" build >&2
  BINARY="$ROOT/bin/sonar"
fi
case "$BINARY" in
  /*) ;;
  *) BINARY="$PWD/$BINARY" ;;
esac
[[ -x "$BINARY" ]] || die "binary is not executable: $BINARY"

tmp="$(mktemp -d "${TMPDIR:-/tmp}/sonar-perf-hotpaths.XXXXXX")"
cleanup() {
  if [[ -n "${APP_PID:-}" ]] && kill -0 "$APP_PID" 2>/dev/null; then
    kill -TERM "$APP_PID" 2>/dev/null || true
    sleep 0.2
    kill -KILL "$APP_PID" 2>/dev/null || true
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT

calc_limit() {
  awk -v b="$1" -v t="$2" -v f="$3" 'BEGIN { printf "%.4f", b * (1 + t / 100) + f }'
}
calc_ratio() {
  awk -v v="$1" -v l="$2" 'BEGIN { if (l <= 0) printf "0.0"; else printf "%.1f", v * 100 / l }'
}
status_for() {
  awk -v v="$1" -v l="$2" 'BEGIN { if (v > l) print "FAIL"; else print "PASS" }'
}

parse_startup_ms() {
  local file="$1" stage="$2"
  [[ -f "$file" ]] || return 1
  awk -v stage="$stage" '
    /^\+[[:space:]]*[0-9]+ms/ {
      if ($0 ~ stage) {
        line=$0
        sub(/^\+[[:space:]]*/, "", line)
        sub(/ms.*/, "", line)
        print line
        found=1
      }
    }
    END { if (!found) exit 1 }' "$file"
}

parse_dir_load_ms() {
  local file="$1"
  [[ -f "$file" ]] || return 1
  awk '
    /ui[.]initial_dir_load/ && /dur=/ {
      if (match($0, /dur=[0-9.]+(ns|µs|us|ms|s)/)) {
        v=substr($0, RSTART+4, RLENGTH-4)
        if (v ~ /ms$/) { sub(/ms$/, "", v); printf "%.3f\n", v+0; found=1 }
        else if (v ~ /µs$/ || v ~ /us$/) { gsub(/[^0-9.]/, "", v); printf "%.3f\n", (v+0)/1000; found=1 }
        else if (v ~ /ns$/) { gsub(/[^0-9.]/, "", v); printf "%.5f\n", (v+0)/1000000; found=1 }
        else if (v ~ /s$/) { sub(/s$/, "", v); printf "%.3f\n", (v+0)*1000; found=1 }
      }
    }
    END { if (!found) exit 1 }' "$file"
}

wait_for_file_pattern() {
  local file="$1" pattern="$2" timeout_s="$3" tries=0 max
  max=$((timeout_s * 20))
  while (( tries < max )); do
    [[ -f "$file" ]] && grep -qE "$pattern" "$file" 2>/dev/null && return 0
    sleep 0.05
    tries=$((tries + 1))
  done
  return 1
}

stop_app() {
  local pid="$1"
  kill -TERM "$pid" 2>/dev/null || true
  local tries=0
  while kill -0 "$pid" 2>/dev/null && (( tries < 30 )); do
    sleep 0.1
    tries=$((tries + 1))
  done
  kill -KILL "$pid" 2>/dev/null || true
  wait "$pid" 2>/dev/null || true
}

rss_kb() {
  ps -o rss= -p "$1" 2>/dev/null | tr -d '[:space:]' || echo 0
}

cache_ready() {
  local dir="$1"
  [[ -n "$dir" ]] && find "$dir" -type f 2>/dev/null | grep -q .
}

# --- 1. Launch into a 10k-file directory ------------------------------------
echo "==> Creating 10k-file directory..."
dir10k="$tmp/flat-10000"
mkdir -p "$dir10k"
for i in $(seq 1 10000); do
  : > "$dir10k/file_$i.txt"
done

sample10k="$tmp/sample-10k"
mkdir -p "$sample10k"
log10k="$sample10k/.local/share/sonar/startup.log"
env HOME="$sample10k" \
  XDG_CONFIG_HOME="$sample10k/.config" \
  XDG_DATA_HOME="$sample10k/.local/share" \
  SONAR_STARTUP_PROFILE=1 \
  "$BINARY" "$dir10k" >"$sample10k/app.log" 2>&1 &
APP_PID=$!
if ! wait_for_file_pattern "$log10k" 'ui[.]first_frame' 30; then
  echo "--- app output ---" >&2; tail -40 "$sample10k/app.log" >&2 || true
  echo "--- startup.log ---" >&2; cat "$log10k" >&2 || true
  die "10k directory launch did not reach ui.first_frame"
fi
wait_for_file_pattern "$log10k" 'ui[.]initial_dir_load' 3 || true
dir_fds=""
if command -v lsof >/dev/null 2>&1; then
  dir_fds="$(lsof -p "$APP_PID" 2>/dev/null | tail -n +2 | wc -l | tr -d '[:space:]')"
elif [[ -d "/proc/$APP_PID/fd" ]]; then
  dir_fds="$(ls "/proc/$APP_PID/fd" | wc -l | tr -d '[:space:]')"
fi
dir_rss_kb="$(rss_kb "$APP_PID")"
stop_app "$APP_PID"
APP_PID=""
dir_first_frame="$(parse_startup_ms "$log10k" 'ui[.]first_frame')" || die "missing ui.first_frame"
dir_load_ms="$(parse_dir_load_ms "$log10k" || echo 0)"
dir_rss_mib="$(awk -v kb="$dir_rss_kb" 'BEGIN { printf "%.2f", kb/1024 }')"
echo "    10k dir: first_frame=${dir_first_frame}ms load=${dir_load_ms}ms fds=${dir_fds} rss=${dir_rss_mib}MiB"

# --- 2. PDF preview cold/warm RSS and background prewarm --------------------
echo "==> Measuring PDF preview memory and prewarm..."
cat >"$tmp/tiny.b64" <<'PDFB64'
JVBERi0xLjQKMSAwIG9iago8PCAvVHlwZSAvQ2F0YWxvZyAvUGFnZXMgMiAwIFIgPj4KZW5kb2JqCjIgMCBvYmoKPDwgL1R5cGUgL1BhZ2VzIC9LaWRzIFszIDAgUiA1IDAgUl0gL0NvdW50IDIgPj4KZW5kb2JqCjMgMCBvYmoKPDwgL1R5cGUgL1BhZ2UgL1BhcmVudCAyIDAgUiAvTWVkaWFCb3ggWzAgMCA2MTIgNzkyXSAvQ29udGVudHMgNCAwIFIgL1Jlc291cmNlcyA8PCAvRm9udCA8PCAvRjEgNyAwIFIgPj4gPj4gPj4KZW5kb2JqCjQgMCBvYmoKPDwgL0xlbmd0aCA1NyA+PgpzdHJlYW0KQlQgL0YxIDI0IFRmIDcyIDcyMCBUZCAoU29uYXIgUERGIHBlcmYgdGVzdCBwYWdlIDEpIFRqIEVUCmVuZHN0cmVhbQplbmRvYmoKNSAwIG9iago8PCAvVHlwZSAvUGFnZSAvUGFyZW50IDIgMCBSIC9NZWRpYUJveCBbMCAwIDYxMiA3OTJdIC9Db250ZW50cyA2IDAgUiAvUmVzb3VyY2VzIDw8IC9Gb250IDw8IC9GMSA3IDAgUiA+PiA+PiA+PgplbmRvYmoKNiAwIG9iago8PCAvTGVuZ3RoIDU3ID4+CnN0cmVhbQpCVCAvRjEgMjQgVGYgNzIgNzIwIFRkIChTb25hciBQREYgcGVyZiB0ZXN0IHBhZ2UgMikgVGogRVQKZW5kc3RyZWFtCmVuZG9iago3IDAgb2JqCjw8IC9UeXBlIC9Gb250IC9TdWJ0eXBlIC9UeXBlMSAvQmFzZUZvbnQgL0hlbHZldGljYSA+PgplbmRvYmoKeHJlZgowIDgKMDAwMDAwMDAwMCA2NTUzNSBmIAowMDAwMDAwMDA5IDAwMDAwIG4gCjAwMDAwMDAwNTggMDAwMDAgbiAKMDAwMDAwMDEyMSAwMDAwMCBuIAowMDAwMDAwMjQ3IDAwMDAwIG4gCjAwMDAwMDAzNTQgMDAwMDAgbiAKMDAwMDAwMDQ4MCAwMDAwMCBuIAowMDAwMDAwNTg3IDAwMDAwIG4gCnRyYWlsZXIKPDwgL1NpemUgOCAvUm9vdCAxIDAgUiA+PgpzdGFydHhyZWYKNjU3CiUlRU9GCg==
PDFB64
if ! base64 -D <"$tmp/tiny.b64" >"$tmp/tiny.pdf" 2>/dev/null; then
  base64 -d <"$tmp/tiny.b64" >"$tmp/tiny.pdf"
fi

# 2a. Cold-cache direct PDF launch creates the cache via child helper; main RSS
# must stay low, then a second launch on the same data dir uses the warm cache.
pdf_state="$tmp/sample-pdf"
mkdir -p "$pdf_state/.local/share/sonar"
logpdf="$pdf_state/.local/share/sonar/startup.log"
env HOME="$pdf_state" XDG_CONFIG_HOME="$pdf_state/.config" XDG_DATA_HOME="$pdf_state/.local/share" \
  "$BINARY" "$tmp/tiny.pdf" >"$pdf_state/app-cold.log" 2>&1 &
APP_PID=$!
wait_for_file_pattern "$logpdf" 'ui[.]first_frame' 30 || true
pdf_cache_dir="$pdf_state/.local/share/sonar/pdfium-cache"
for _ in $(seq 1 150); do
  cache_ready "$pdf_cache_dir" && break
  sleep 0.1
done
sleep 0.5
pdf_cold_rss_kb="$(rss_kb "$APP_PID")"
stop_app "$APP_PID"
APP_PID=""
cache_ready "$pdf_cache_dir" || die "PDF preview did not create the wazero compilation cache"
rm -f "$logpdf"
env HOME="$pdf_state" XDG_CONFIG_HOME="$pdf_state/.config" XDG_DATA_HOME="$pdf_state/.local/share" \
  "$BINARY" "$tmp/tiny.pdf" >"$pdf_state/app-warm.log" 2>&1 &
APP_PID=$!
wait_for_file_pattern "$logpdf" 'ui[.]first_frame' 30 || true
sleep 3
pdf_warm_rss_kb="$(rss_kb "$APP_PID")"
stop_app "$APP_PID"
APP_PID=""
pdf_cold_rss_mib="$(awk -v kb="$pdf_cold_rss_kb" 'BEGIN { printf "%.2f", kb/1024 }')"
pdf_warm_rss_mib="$(awk -v kb="$pdf_warm_rss_kb" 'BEGIN { printf "%.2f", kb/1024 }')"
echo "    PDF preview: cold-cache rss=${pdf_cold_rss_mib}MiB warm-cache rss=${pdf_warm_rss_mib}MiB"

# 2b. Background prewarm: bare launch warms cache after ~2s, then a PDF launch
# with the same data dir becomes ready quickly without a cold compile.
prewarm_state="$tmp/sample-pdf-prewarm"
mkdir -p "$prewarm_state/.local/share/sonar"
prewarm_cache="$prewarm_state/.local/share/sonar/pdfium-cache"
prewarm_t0="$(python3 -c 'import time; print(time.time())' 2>/dev/null || date +%s)"
env HOME="$prewarm_state" XDG_CONFIG_HOME="$prewarm_state/.config" XDG_DATA_HOME="$prewarm_state/.local/share" \
  "$BINARY" >"$prewarm_state/bare.log" 2>&1 &
APP_PID=$!
pdf_prewarm_ms=""
for _ in $(seq 1 200); do
  if cache_ready "$prewarm_cache"; then
    prewarm_t1="$(python3 -c 'import time; print(time.time())' 2>/dev/null || date +%s)"
    pdf_prewarm_ms="$(awk -v a="$prewarm_t0" -v b="$prewarm_t1" 'BEGIN { printf "%.0f", (b-a)*1000 }')"
    break
  fi
  sleep 0.1
done
prewarm_parent_rss_kb="$(rss_kb "$APP_PID")"
stop_app "$APP_PID"
APP_PID=""
[[ -n "$pdf_prewarm_ms" ]] || die "background PDF cache prewarm did not complete"
rm -f "$prewarm_state/.local/share/sonar/startup.log"
pdf_launch_t0="$(python3 -c 'import time; print(time.time())' 2>/dev/null || date +%s)"
env HOME="$prewarm_state" XDG_CONFIG_HOME="$prewarm_state/.config" XDG_DATA_HOME="$prewarm_state/.local/share" \
  "$BINARY" "$tmp/tiny.pdf" >"$prewarm_state/pdf.log" 2>&1 &
APP_PID=$!
pdf_prewarmed_ready_ms=""
for _ in $(seq 1 250); do
  rss="$(rss_kb "$APP_PID")"
  if [[ -n "$rss" && "$rss" -ge $((170 * 1024)) ]]; then
    t1="$(python3 -c 'import time; print(time.time())' 2>/dev/null || date +%s)"
    pdf_prewarmed_ready_ms="$(awk -v a="$pdf_launch_t0" -v b="$t1" 'BEGIN { printf "%.0f", (b-a)*1000 }')"
    break
  fi
  sleep 0.02
done
pdf_prewarmed_rss_kb="$(rss_kb "$APP_PID")"
stop_app "$APP_PID"
APP_PID=""
[[ -n "$pdf_prewarmed_ready_ms" ]] || pdf_prewarmed_ready_ms=99999
pdf_prewarmed_rss_mib="$(awk -v kb="$pdf_prewarmed_rss_kb" 'BEGIN { printf "%.2f", kb/1024 }')"
echo "    PDF prewarm: cache=${pdf_prewarm_ms}ms parent_rss=$(awk -v kb="$prewarm_parent_rss_kb" 'BEGIN { printf "%.1f", kb/1024 }')MiB prewarmed_rss=${pdf_prewarmed_rss_mib}MiB"

# --- 3. Go benchmark guards -------------------------------------------------
listdir_ms=0; listdir_allocs=0; excel_ms=0; excel_allocs=0
word_ms=0; word_allocs=0; pdftext_ms=0; pdftext_allocs=0; search_ms=0
mount_stat_ns=0; mount_list_ms=0; webdav_ms=0; s3_ms=0; smb_ms=0; ssh_ms=0
local_hash_ms=0; local_copy_ms=0; audio_ms=0; video_ms=0
if [[ "$APP_ONLY" == "0" ]]; then
  echo "==> Running Go benchmark guards..."
  run_bench() {
    local pkg="$1" pattern="$2" benchtime="$3" file="$4"
    (cd "$ROOT" && CGO_ENABLED=0 go test $SONAR_GO_GCFLAGS "$pkg" -run '^$' -bench "$pattern" -benchmem -benchtime="$benchtime" -count=1) >"$file" 2>&1 || {
      cat "$file" >&2
      die "benchmark failed: $pkg $pattern"
    }
  }
  bench_metric() {
    local file="$1" idx="$2"
    awk -v idx="$idx" '$1 ~ /^Benchmark/ { print $idx; exit }' "$file"
  }
  ns_to_ms() { awk -v ns="$1" 'BEGIN { printf "%.3f", ns/1000000 }'; }

  listdir_out="$tmp/listdir.txt"
  run_bench ./internal/provider/local '^BenchmarkListDir10k$' 3x "$listdir_out"
  listdir_ms="$(ns_to_ms "$(bench_metric "$listdir_out" 3)")"
  listdir_allocs="$(bench_metric "$listdir_out" 7)"

  excel_out="$tmp/excel.txt"
  run_bench ./internal/preview '^BenchmarkParseExcel10kRows$' 2x "$excel_out"
  excel_ms="$(ns_to_ms "$(bench_metric "$excel_out" 3)")"
  excel_allocs="$(bench_metric "$excel_out" 7)"

  word_out="$tmp/word.txt"
  run_bench ./internal/preview '^BenchmarkParseWord2000Paragraphs$' 3x "$word_out"
  word_ms="$(ns_to_ms "$(bench_metric "$word_out" 3)")"
  word_allocs="$(bench_metric "$word_out" 7)"

  pdftext_out="$tmp/pdftext.txt"
  run_bench ./internal/pdfnative '^BenchmarkPDFPageTextDense$' 2x "$pdftext_out"
  pdftext_ms="$(ns_to_ms "$(bench_metric "$pdftext_out" 3)")"
  pdftext_allocs="$(bench_metric "$pdftext_out" 7)"

  search_out="$tmp/search.txt"
  run_bench ./internal/search '^BenchmarkSearchFuzzy200K$' 1x "$search_out"
  search_ms="$(ns_to_ms "$(bench_metric "$search_out" 3)")"

  mount_stat_out="$tmp/mount-stat.txt"
  run_bench ./internal/mountfs '^BenchmarkMountFSStatCached$' 20x "$mount_stat_out"
  mount_stat_ns="$(bench_metric "$mount_stat_out" 3)"
  mount_list_out="$tmp/mount-list.txt"
  run_bench ./internal/mountfs '^BenchmarkMountFSListDirCached1000$' 10x "$mount_list_out"
  mount_list_ms="$(ns_to_ms "$(bench_metric "$mount_list_out" 3)")"

  webdav_out="$tmp/webdav.txt"
  run_bench ./internal/provider/webdav '^BenchmarkWebDAVListDir200$' 3x "$webdav_out"
  webdav_ms="$(ns_to_ms "$(bench_metric "$webdav_out" 3)")"

  s3_out="$tmp/s3.txt"
  run_bench ./internal/provider/s3 '^BenchmarkS3List1000$' 3x "$s3_out"
  s3_ms="$(ns_to_ms "$(bench_metric "$s3_out" 3)")"

  smb_out="$tmp/smb.txt"
  run_bench ./internal/provider/smb '^BenchmarkSMBListDir500$' 5x "$smb_out"
  smb_ms="$(ns_to_ms "$(bench_metric "$smb_out" 3)")"

  ssh_out="$tmp/ssh.txt"
  run_bench ./internal/provider/ssh '^BenchmarkSSHListDir300$' 2x "$ssh_out"
  ssh_ms="$(ns_to_ms "$(bench_metric "$ssh_out" 3)")"

  hash_out="$tmp/hash.txt"
  run_bench ./internal/provider/local '^BenchmarkLocalHash32MB$' 2x "$hash_out"
  local_hash_ms="$(ns_to_ms "$(bench_metric "$hash_out" 3)")"

  copy_out="$tmp/copy.txt"
  run_bench ./internal/provider/local '^BenchmarkLocalCopy8MB$' 2x "$copy_out"
  local_copy_ms="$(ns_to_ms "$(bench_metric "$copy_out" 3)")"

  audio_out="$tmp/audio.txt"
  run_bench ./internal/ui/mainwin '^BenchmarkNativeAudioDecodeWAV10s$' 3x "$audio_out"
  audio_ms="$(ns_to_ms "$(bench_metric "$audio_out" 3)")"

  video_out="$tmp/video.txt"
  run_bench ./internal/ui/mainwin '^BenchmarkNativeVideoRangeStream8MB$' 3x "$video_out"
  video_ms="$(ns_to_ms "$(bench_metric "$video_out" 3)")"
fi

# --- 4. Evaluate thresholds -------------------------------------------------
dir_ff_limit="$(calc_limit "$HOT_DIR10K_FIRST_FRAME_BASE_MS" "$HOT_DIR10K_FIRST_FRAME_TOLERANCE_PCT" "$HOT_DIR10K_FIRST_FRAME_NOISE_FLOOR_MS")"
pdf_rss_limit="$(calc_limit "$HOT_PDF_WARM_RSS_BASE_MIB" "$HOT_PDF_WARM_RSS_TOLERANCE_PCT" "$HOT_PDF_WARM_RSS_NOISE_FLOOR_MIB")"
pdf_cold_rss_limit="$(calc_limit "$HOT_PDF_COLD_RSS_BASE_MIB" "$HOT_PDF_COLD_RSS_TOLERANCE_PCT" "$HOT_PDF_COLD_RSS_NOISE_FLOOR_MIB")"
prewarm_limit="$(calc_limit "$HOT_PDF_PREWARM_BASE_MS" "$HOT_PDF_PREWARM_TOLERANCE_PCT" "$HOT_PDF_PREWARM_NOISE_FLOOR_MS")"
prewarmed_limit="$(calc_limit "$HOT_PDF_PREWARMED_READY_BASE_MS" "$HOT_PDF_PREWARMED_READY_TOLERANCE_PCT" "$HOT_PDF_PREWARMED_READY_NOISE_FLOOR_MS")"
listdir_allocs_limit="$(calc_limit "$HOT_LISTDIR_10K_ALLOCS_BASE" "$HOT_LISTDIR_10K_ALLOCS_TOLERANCE_PCT" 0)"
listdir_time_limit="$(calc_limit "$HOT_LISTDIR_10K_TIME_BASE_MS" "$HOT_LISTDIR_10K_TIME_TOLERANCE_PCT" "$HOT_LISTDIR_10K_TIME_NOISE_FLOOR_MS")"
excel_allocs_limit="$(calc_limit "$HOT_EXCEL_10K_ALLOCS_BASE" "$HOT_EXCEL_10K_ALLOCS_TOLERANCE_PCT" 0)"
word_allocs_limit="$(calc_limit "$HOT_WORD_2000_ALLOCS_BASE" "$HOT_WORD_2000_ALLOCS_TOLERANCE_PCT" 0)"
pdftext_allocs_limit="$(calc_limit "$HOT_PDF_PAGETEXT_DENSE_ALLOCS_BASE" "$HOT_PDF_PAGETEXT_DENSE_ALLOCS_TOLERANCE_PCT" "$HOT_PDF_PAGETEXT_DENSE_ALLOCS_NOISE_FLOOR")"
search_time_limit="$(calc_limit "$HOT_SEARCH_200K_TIME_BASE_MS" "$HOT_SEARCH_200K_TIME_TOLERANCE_PCT" "$HOT_SEARCH_200K_TIME_NOISE_FLOOR_MS")"
mount_stat_limit="$(calc_limit "$HOT_MOUNT_STAT_BASE_NS" "$HOT_MOUNT_STAT_TOLERANCE_PCT" "$HOT_MOUNT_STAT_NOISE_FLOOR_NS")"
mount_list_limit="$(calc_limit "$HOT_MOUNT_LIST_BASE_MS" "$HOT_MOUNT_LIST_TOLERANCE_PCT" "$HOT_MOUNT_LIST_NOISE_FLOOR_MS")"
webdav_limit="$(calc_limit "$HOT_WEBDAV_LIST_BASE_MS" "$HOT_WEBDAV_LIST_TOLERANCE_PCT" "$HOT_WEBDAV_LIST_NOISE_FLOOR_MS")"
s3_limit="$(calc_limit "$HOT_S3_LIST_BASE_MS" "$HOT_S3_LIST_TOLERANCE_PCT" "$HOT_S3_LIST_NOISE_FLOOR_MS")"
smb_limit="$(calc_limit "$HOT_SMB_LIST_BASE_MS" "$HOT_SMB_LIST_TOLERANCE_PCT" "$HOT_SMB_LIST_NOISE_FLOOR_MS")"
ssh_limit="$(calc_limit "$HOT_SSH_LIST_BASE_MS" "$HOT_SSH_LIST_TOLERANCE_PCT" "$HOT_SSH_LIST_NOISE_FLOOR_MS")"
local_hash_limit="$(calc_limit "$HOT_LOCAL_HASH_BASE_MS" "$HOT_LOCAL_HASH_TOLERANCE_PCT" "$HOT_LOCAL_HASH_NOISE_FLOOR_MS")"
local_copy_limit="$(calc_limit "$HOT_LOCAL_COPY_BASE_MS" "$HOT_LOCAL_COPY_TOLERANCE_PCT" "$HOT_LOCAL_COPY_NOISE_FLOOR_MS")"
audio_limit="$(calc_limit "$HOT_AUDIO_DECODE_BASE_MS" "$HOT_AUDIO_DECODE_TOLERANCE_PCT" "$HOT_AUDIO_DECODE_NOISE_FLOOR_MS")"
video_limit="$(calc_limit "$HOT_VIDEO_STREAM_BASE_MS" "$HOT_VIDEO_STREAM_TOLERANCE_PCT" "$HOT_VIDEO_STREAM_NOISE_FLOOR_MS")"

dir_ff_status="$(status_for "$dir_first_frame" "$dir_ff_limit")"
dir_fds_status="$(awk -v v="${dir_fds:-0}" -v l="$HOT_DIR10K_MAX_FDS" 'BEGIN { print (v=="" || v+0>l) ? "FAIL" : "PASS" }')"
pdf_rss_status="$(status_for "$pdf_warm_rss_mib" "$pdf_rss_limit")"
pdf_cold_rss_status="$(status_for "$pdf_cold_rss_mib" "$pdf_cold_rss_limit")"
prewarm_status="$(status_for "$pdf_prewarm_ms" "$prewarm_limit")"
prewarmed_status="$(status_for "$pdf_prewarmed_ready_ms" "$prewarmed_limit")"
if [[ "$APP_ONLY" == "1" ]]; then
  listdir_allocs_status="SKIP"; listdir_time_status="SKIP"; excel_status="SKIP"; word_status="SKIP"
  pdftext_status="SKIP"; search_status="SKIP"; mount_stat_status="SKIP"; mount_list_status="SKIP"
  webdav_status="SKIP"; s3_status="SKIP"; smb_status="SKIP"; ssh_status="SKIP"
  local_hash_status="SKIP"; local_copy_status="SKIP"; audio_status="SKIP"; video_status="SKIP"
else
  listdir_allocs_status="$(status_for "$listdir_allocs" "$listdir_allocs_limit")"
  listdir_time_status="$(status_for "$listdir_ms" "$listdir_time_limit")"
  excel_status="$(status_for "$excel_allocs" "$excel_allocs_limit")"
  word_status="$(status_for "$word_allocs" "$word_allocs_limit")"
  pdftext_status="$(status_for "$pdftext_allocs" "$pdftext_allocs_limit")"
  search_status="$(status_for "$search_ms" "$search_time_limit")"
  mount_stat_status="$(status_for "$mount_stat_ns" "$mount_stat_limit")"
  mount_list_status="$(status_for "$mount_list_ms" "$mount_list_limit")"
  webdav_status="$(status_for "$webdav_ms" "$webdav_limit")"
  s3_status="$(status_for "$s3_ms" "$s3_limit")"
  smb_status="$(status_for "$smb_ms" "$smb_limit")"
  ssh_status="$(status_for "$ssh_ms" "$ssh_limit")"
  local_hash_status="$(status_for "$local_hash_ms" "$local_hash_limit")"
  local_copy_status="$(status_for "$local_copy_ms" "$local_copy_limit")"
  audio_status="$(status_for "$audio_ms" "$audio_limit")"
  video_status="$(status_for "$video_ms" "$video_limit")"
fi

overall="PASS"
for s in "$dir_ff_status" "$dir_fds_status" "$pdf_rss_status" "$pdf_cold_rss_status" "$prewarm_status" "$prewarmed_status" \
  "$listdir_allocs_status" "$listdir_time_status" "$excel_status" "$word_status" "$pdftext_status" "$search_status" \
  "$mount_stat_status" "$mount_list_status" "$webdav_status" "$s3_status" "$smb_status" "$ssh_status" \
  "$local_hash_status" "$local_copy_status" "$audio_status" "$video_status"; do
  [[ "$s" == "FAIL" ]] && overall="FAIL"
done

metrics_file="$OUT_DIR/metrics.env"
{
  printf 'HOT_DIR10K_FIRST_FRAME_MS=%s\n' "$dir_first_frame"
  printf 'HOT_DIR10K_DIR_LOAD_MS=%s\n' "$dir_load_ms"
  printf 'HOT_DIR10K_OPEN_FDS=%s\n' "${dir_fds:-0}"
  printf 'HOT_DIR10K_RSS_MIB=%s\n' "$dir_rss_mib"
  printf 'HOT_PDF_COLD_RSS_MIB=%s\n' "$pdf_cold_rss_mib"
  printf 'HOT_PDF_WARM_RSS_MIB=%s\n' "$pdf_warm_rss_mib"
  printf 'HOT_PDF_PREWARM_MS=%s\n' "$pdf_prewarm_ms"
  printf 'HOT_PDF_PREWARMED_READY_MS=%s\n' "$pdf_prewarmed_ready_ms"
  printf 'HOT_PDF_PREWARMED_RSS_MIB=%s\n' "$pdf_prewarmed_rss_mib"
  printf 'HOT_LISTDIR_10K_MS=%s\n' "$listdir_ms"
  printf 'HOT_LISTDIR_10K_ALLOCS=%s\n' "$listdir_allocs"
  printf 'HOT_EXCEL_10K_MS=%s\n' "$excel_ms"
  printf 'HOT_EXCEL_10K_ALLOCS=%s\n' "$excel_allocs"
  printf 'HOT_WORD_2000_MS=%s\n' "$word_ms"
  printf 'HOT_WORD_2000_ALLOCS=%s\n' "$word_allocs"
  printf 'HOT_PDF_PAGETEXT_DENSE_MS=%s\n' "$pdftext_ms"
  printf 'HOT_PDF_PAGETEXT_DENSE_ALLOCS=%s\n' "$pdftext_allocs"
  printf 'HOT_SEARCH_200K_MS=%s\n' "$search_ms"
  printf 'HOT_MOUNT_STAT_NS=%s\n' "$mount_stat_ns"
  printf 'HOT_MOUNT_LIST_MS=%s\n' "$mount_list_ms"
  printf 'HOT_WEBDAV_LIST_MS=%s\n' "$webdav_ms"
  printf 'HOT_S3_LIST_MS=%s\n' "$s3_ms"
  printf 'HOT_SMB_LIST_MS=%s\n' "$smb_ms"
  printf 'HOT_SSH_LIST_MS=%s\n' "$ssh_ms"
  printf 'HOT_LOCAL_HASH_MS=%s\n' "$local_hash_ms"
  printf 'HOT_LOCAL_COPY_MS=%s\n' "$local_copy_ms"
  printf 'HOT_AUDIO_DECODE_MS=%s\n' "$audio_ms"
  printf 'HOT_VIDEO_STREAM_MS=%s\n' "$video_ms"
  printf 'HOT_OVERALL=%s\n' "$overall"
} > "$metrics_file"

report="$OUT_DIR/report.md"
row() {
  printf '| %s | %s | %s | %s | %s |\n' "$1" "$2" "$3" "$(calc_ratio "$4" "$5")%" "$6"
}
{
  if [[ "$overall" == PASS ]]; then icon="✅"; else icon="❌"; fi
  printf '## 热点性能守卫：%s %s\n\n' "$overall" "$icon"
  printf -- '- 提交：`%s`\n' "$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
  printf -- '- 环境：%s / %s\n' "$(uname -sr)" "$(uname -m)"
  if [[ "$APP_ONLY" == "1" ]]; then
    printf -- '- 模式：`--app-only`（跳过 Go benchmark 守卫）\n'
  fi
  printf '\n| 指标 | 本次 | 上限 | 占上限 | 状态 |\n'
  printf '| --- | ---: | ---: | ---: | --- |\n'
  row "10k 目录启动首帧" "${dir_first_frame} ms" "$(printf '%.2f' "$dir_ff_limit") ms" "$dir_first_frame" "$dir_ff_limit" "$dir_ff_status"
  row "10k 目录打开 FD 数" "${dir_fds:-0}" "$HOT_DIR10K_MAX_FDS" "${dir_fds:-1}" "$HOT_DIR10K_MAX_FDS" "$dir_fds_status"
  row "PDF 预览冷缓存首启 RSS" "${pdf_cold_rss_mib} MiB" "$(printf '%.2f' "$pdf_cold_rss_limit") MiB" "$pdf_cold_rss_mib" "$pdf_cold_rss_limit" "$pdf_cold_rss_status"
  row "PDF 预览热缓存 RSS" "${pdf_warm_rss_mib} MiB" "$(printf '%.2f' "$pdf_rss_limit") MiB" "$pdf_warm_rss_mib" "$pdf_rss_limit" "$pdf_rss_status"
  row "PDF 后台预热耗时" "${pdf_prewarm_ms} ms" "$(printf '%.2f' "$prewarm_limit") ms" "$pdf_prewarm_ms" "$prewarm_limit" "$prewarm_status"
  row "PDF 预热后打开就绪" "${pdf_prewarmed_ready_ms} ms" "$(printf '%.2f' "$prewarmed_limit") ms" "$pdf_prewarmed_ready_ms" "$prewarmed_limit" "$prewarmed_status"
  row "ListDir 10k 分配次数" "$listdir_allocs" "$(printf '%.0f' "$listdir_allocs_limit")" "$listdir_allocs" "$listdir_allocs_limit" "$listdir_allocs_status"
  row "ListDir 10k 耗时" "${listdir_ms} ms" "$(printf '%.2f' "$listdir_time_limit") ms" "$listdir_ms" "$listdir_time_limit" "$listdir_time_status"
  row "Excel 10k 行解析分配次数" "$excel_allocs" "$(printf '%.0f' "$excel_allocs_limit")" "$excel_allocs" "$excel_allocs_limit" "$excel_status"
  row "Word 2000 段解析分配次数" "$word_allocs" "$(printf '%.0f' "$word_allocs_limit")" "$word_allocs" "$word_allocs_limit" "$word_status"
  row "PDF 密集页 PageText 分配次数" "$pdftext_allocs" "$(printf '%.0f' "$pdftext_allocs_limit")" "$pdftext_allocs" "$pdftext_allocs_limit" "$pdftext_status"
  row "200K 模糊搜索耗时" "${search_ms} ms" "$(printf '%.2f' "$search_time_limit") ms" "$search_ms" "$search_time_limit" "$search_status"
  row "Mount VFS Stat（缓存）" "${mount_stat_ns} ns" "$(printf '%.0f' "$mount_stat_limit") ns" "$mount_stat_ns" "$mount_stat_limit" "$mount_stat_status"
  row "Mount VFS ListDir 1000（缓存）" "${mount_list_ms} ms" "$(printf '%.2f' "$mount_list_limit") ms" "$mount_list_ms" "$mount_list_limit" "$mount_list_status"
  row "WebDAV ListDir 200" "${webdav_ms} ms" "$(printf '%.2f' "$webdav_limit") ms" "$webdav_ms" "$webdav_limit" "$webdav_status"
  row "S3 List 1000" "${s3_ms} ms" "$(printf '%.2f' "$s3_limit") ms" "$s3_ms" "$s3_limit" "$s3_status"
  row "SMB ListDir 500" "${smb_ms} ms" "$(printf '%.2f' "$smb_limit") ms" "$smb_ms" "$smb_limit" "$smb_status"
  row "SSH ListDir 300" "${ssh_ms} ms" "$(printf '%.2f' "$ssh_limit") ms" "$ssh_ms" "$ssh_limit" "$ssh_status"
  row "本机 Hash 32MB" "${local_hash_ms} ms" "$(printf '%.2f' "$local_hash_limit") ms" "$local_hash_ms" "$local_hash_limit" "$local_hash_status"
  row "本机 Copy 8MB" "${local_copy_ms} ms" "$(printf '%.2f' "$local_copy_limit") ms" "$local_copy_ms" "$local_copy_limit" "$local_copy_status"
  row "原生音频 WAV 10s 解码" "${audio_ms} ms" "$(printf '%.2f' "$audio_limit") ms" "$audio_ms" "$audio_limit" "$audio_status"
  row "原生视频 8MB Range 流读取" "${video_ms} ms" "$(printf '%.2f' "$video_limit") ms" "$video_ms" "$video_limit" "$video_status"
  printf '\n> 参考值：10k 目录加载 %s ms；PDF 预热时主进程 RSS %s MiB；Excel 解析 %s ms；Word 解析 %s ms；PDF PageText %s ms。\n' \
    "$dir_load_ms" "$(awk -v kb="$prewarm_parent_rss_kb" 'BEGIN { printf "%.1f", kb/1024 }')" "$excel_ms" "$word_ms" "$pdftext_ms"
} > "$report"

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  cat "$report" >> "$GITHUB_STEP_SUMMARY"
  printf '\n' >> "$GITHUB_STEP_SUMMARY"
fi

echo "perf-hotpaths: $overall"
cat "$report"
echo "  metrics: $metrics_file"
[[ "$overall" == PASS ]]
