#!/usr/bin/env bash
# Performance regression gate for Sonar.
#
# Measures the three README first-screen promises:
#   - cold start to first frame (ui.first_frame from a fresh data dir)
#   - idle RSS 5 seconds after launch
#   - CGO_ENABLED=0 release binary size
#
# Usage:
#   ./packaging/perf-gate.sh run [--baseline FILE] [--binary PATH]
#                                [--samples N] [--idle-wait SECONDS] [--out-dir DIR]
#   ./packaging/perf-gate.sh report --metrics FILE [--baseline FILE]
#                                   [--out-dir DIR] [--report FILE] [--json FILE] [--soft]
#   ./packaging/perf-gate.sh median N...
#   ./packaging/perf-gate.sh parse-startup-log FILE
#
# "run" builds bin/sonar unless --binary is supplied, writes metrics.env,
# report.md and report.json into the output directory, appends report.md to
# $GITHUB_STEP_SUMMARY when set, and exits non-zero when a threshold is exceeded.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

die() {
  echo "perf-gate: $*" >&2
  exit 1
}

usage() {
  cat <<'EOF'
Usage:
  perf-gate.sh run [--baseline FILE] [--binary PATH] [--samples N]
                   [--idle-wait SECONDS] [--out-dir DIR]
  perf-gate.sh report --metrics FILE [--baseline FILE] [--out-dir DIR]
                      [--report FILE] [--json FILE] [--soft]
  perf-gate.sh median N...
  perf-gate.sh parse-startup-log FILE

Environment in CI:
  GITHUB_STEP_SUMMARY  report.md is appended when this variable is set.

Default baseline: packaging/perf-baseline.env
Default out dir:  perf-report/
EOF
}

is_uint() {
  case "$1" in
    ''|*[!0-9]*) return 1 ;;
    *) return 0 ;;
  esac
}

is_number() {
  awk -v v="$1" 'BEGIN { exit !(v ~ /^[0-9]+([.][0-9]+)?$/) }'
}

require_number() {
  local name="$1" value="$2"
  if [[ -z "$value" ]]; then
    die "missing required value: $name"
  fi
  if ! is_number "$value"; then
    die "$name must be a non-negative number, got: $value"
  fi
}

median_numbers() {
  if [[ $# -eq 0 ]]; then
    die "median needs at least one number"
  fi
  local n
  for n in "$@"; do
    if ! is_number "$n"; then
      die "median: invalid number: $n"
    fi
  done
  printf '%s\n' "$@" | sort -n | awk '
    { a[NR] = $1 }
    END {
      if (NR == 0) exit 1
      if (NR % 2 == 1) printf "%.2f\n", a[(NR + 1) / 2]
      else printf "%.2f\n", (a[NR / 2] + a[NR / 2 + 1]) / 2
    }'
}

parse_startup_log() {
  local file="$1"
  [[ -f "$file" ]] || die "startup log not found: $file"
  awk '
    /ui[.]first_frame/ {
      if (match($0, /\+[[:space:]]*[0-9]+ms/)) {
        token = substr($0, RSTART, RLENGTH)
        gsub(/[^0-9]/, "", token)
        value = token
        found = 1
      }
    }
    END {
      if (!found) exit 1
      print value
    }' "$file"
}

startup_log_for_home() {
  # The launch environment always points XDG_DATA_HOME at the fresh sample
  # directory, which config.DataDir() prefers on every platform.
  printf '%s/.local/share/sonar/startup.log' "$1"
}

calc_limit() {
  awk -v b="$1" -v t="$2" -v f="$3" 'BEGIN { printf "%.4f", b * (1 + t / 100) + f }'
}

calc_ratio_pct() {
  awk -v v="$1" -v l="$2" 'BEGIN { if (l <= 0) printf "0.0"; else printf "%.1f", v * 100 / l }'
}

calc_status() {
  awk -v v="$1" -v l="$2" -v w="$3" 'BEGIN {
    if (v > l) print "FAIL"
    else if (v >= l * w / 100) print "WARN"
    else print "PASS"
  }'
}

format_num() {
  awk -v v="$1" 'BEGIN { printf "%.2f", v }'
}

json_escape() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

json_array_from_spaces() {
  local out="[" sep="" item
  for item in $1; do
    out="${out}${sep}${item}"
    sep=","
  done
  printf '%s]' "$out"
}

cpu_model() {
  if [[ "$(uname -s)" == "Darwin" ]]; then
    sysctl -n machdep.cpu.brand_string 2>/dev/null || uname -m
  elif [[ -r /proc/cpuinfo ]]; then
    awk -F: '/model name/ { gsub(/^[[:space:]]+/, "", $2); print $2; exit }' /proc/cpuinfo
  else
    uname -m
  fi
}

load_baseline() {
  local baseline="$1"
  [[ -f "$baseline" ]] || die "baseline file not found: $baseline"
  # shellcheck disable=SC1090
  source "$baseline"
  require_number PERF_COLD_START_BASE_MS "${PERF_COLD_START_BASE_MS:-}"
  require_number PERF_COLD_START_TOLERANCE_PCT "${PERF_COLD_START_TOLERANCE_PCT:-}"
  require_number PERF_COLD_START_NOISE_FLOOR_MS "${PERF_COLD_START_NOISE_FLOOR_MS:-0}"
  require_number PERF_IDLE_RSS_BASE_MIB "${PERF_IDLE_RSS_BASE_MIB:-}"
  require_number PERF_IDLE_RSS_TOLERANCE_PCT "${PERF_IDLE_RSS_TOLERANCE_PCT:-}"
  require_number PERF_IDLE_RSS_NOISE_FLOOR_MIB "${PERF_IDLE_RSS_NOISE_FLOOR_MIB:-0}"
  require_number PERF_BINARY_SIZE_BASE_MIB "${PERF_BINARY_SIZE_BASE_MIB:-}"
  require_number PERF_BINARY_SIZE_TOLERANCE_PCT "${PERF_BINARY_SIZE_TOLERANCE_PCT:-}"
  require_number PERF_BINARY_SIZE_NOISE_FLOOR_MIB "${PERF_BINARY_SIZE_NOISE_FLOOR_MIB:-0}"
  require_number PERF_WARN_RATIO_PCT "${PERF_WARN_RATIO_PCT:-95}"
}

write_report() {
  local baseline="$1" metrics="$2" out_dir="$3" report_md="$4" json_path="$5" soft="$6"
  load_baseline "$baseline"
  [[ -f "$metrics" ]] || die "metrics file not found: $metrics"
  # shellcheck disable=SC1090
  source "$metrics"

  require_number PERF_COLD_START_MS "${PERF_COLD_START_MS:-}"
  require_number PERF_IDLE_RSS_MIB "${PERF_IDLE_RSS_MIB:-}"
  require_number PERF_BINARY_SIZE_MIB "${PERF_BINARY_SIZE_MIB:-}"
  local cold_samples="${PERF_COLD_START_SAMPLES:-$PERF_COLD_START_MS}"
  local rss_samples="${PERF_IDLE_RSS_SAMPLES:-$PERF_IDLE_RSS_MIB}"
  local binary_bytes="${PERF_BINARY_SIZE_BYTES:-0}"
  local sample_count="${PERF_SAMPLE_COUNT:-${PERF_SAMPLES:-3}}"

  local cold_limit rss_limit binary_limit
  cold_limit="$(calc_limit "$PERF_COLD_START_BASE_MS" "$PERF_COLD_START_TOLERANCE_PCT" "$PERF_COLD_START_NOISE_FLOOR_MS")"
  rss_limit="$(calc_limit "$PERF_IDLE_RSS_BASE_MIB" "$PERF_IDLE_RSS_TOLERANCE_PCT" "$PERF_IDLE_RSS_NOISE_FLOOR_MIB")"
  binary_limit="$(calc_limit "$PERF_BINARY_SIZE_BASE_MIB" "$PERF_BINARY_SIZE_TOLERANCE_PCT" "$PERF_BINARY_SIZE_NOISE_FLOOR_MIB")"

  local cold_status rss_status binary_status overall_status="PASS"
  cold_status="$(calc_status "$PERF_COLD_START_MS" "$cold_limit" "$PERF_WARN_RATIO_PCT")"
  rss_status="$(calc_status "$PERF_IDLE_RSS_MIB" "$rss_limit" "$PERF_WARN_RATIO_PCT")"
  binary_status="$(calc_status "$PERF_BINARY_SIZE_MIB" "$binary_limit" "$PERF_WARN_RATIO_PCT")"
  case "${cold_status}${rss_status}${binary_status}" in
    *FAIL*) overall_status="FAIL" ;;
    *WARN*) overall_status="WARN" ;;
  esac

  local cold_ratio rss_ratio binary_ratio
  cold_ratio="$(calc_ratio_pct "$PERF_COLD_START_MS" "$cold_limit")"
  rss_ratio="$(calc_ratio_pct "$PERF_IDLE_RSS_MIB" "$rss_limit")"
  binary_ratio="$(calc_ratio_pct "$PERF_BINARY_SIZE_MIB" "$binary_limit")"

  local cold_display rss_display binary_display cold_limit_display rss_limit_display binary_limit_display
  cold_display="$(format_num "$PERF_COLD_START_MS")"
  rss_display="$(format_num "$PERF_IDLE_RSS_MIB")"
  binary_display="$(format_num "$PERF_BINARY_SIZE_MIB")"
  cold_limit_display="$(format_num "$cold_limit")"
  rss_limit_display="$(format_num "$rss_limit")"
  binary_limit_display="$(format_num "$binary_limit")"

  local generated_at commit os_arch cpu go_version runner
  generated_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  commit="$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
  os_arch="$(uname -sr) / $(uname -m)"
  cpu="$(cpu_model)"
  go_version="$(go version 2>/dev/null || echo unknown)"
  runner="${RUNNER_OS:-local}/${RUNNER_ARCH:-$(uname -m)}"

  local cold_samples_csv rss_samples_csv
  cold_samples_csv="$(printf '%s' "$cold_samples" | tr ' ' ',')"
  rss_samples_csv="$(printf '%s' "$rss_samples" | tr ' ' ',')"

  if [[ -n "$out_dir" ]]; then
    mkdir -p "$out_dir"
    [[ -n "$report_md" ]] || report_md="$out_dir/report.md"
    [[ -n "$json_path" ]] || json_path="$out_dir/report.json"
  fi
  [[ -n "$report_md" ]] || die "report path is required (use --out-dir or --report)"
  mkdir -p "$(dirname "$report_md")"

  local summary_icon=""
  case "$overall_status" in
    PASS) summary_icon="✅" ;;
    WARN) summary_icon="⚠️" ;;
    FAIL) summary_icon="❌" ;;
  esac

  {
    printf '## 性能回归门禁：%s %s\n\n' "$overall_status" "$summary_icon"
    printf -- '- 提交：`%s`\n' "$commit"
    printf -- '- 环境：%s（runner: %s）\n' "$os_arch" "$runner"
    printf -- '- CPU：%s\n' "$cpu"
    printf -- '- Go：%s\n' "$go_version"
    printf -- '- 生成时间：%s\n' "$generated_at"
    printf -- '- 采样：冷启动与空闲 RSS 使用 %s 次全新数据目录启动取中位数（空闲 RSS 于启动后 %s 秒读取）；二进制体积为单次测量\n\n' "$sample_count" "${PERF_IDLE_RSS_WAIT_SECONDS:-5}"
    printf '| 指标 | 基线 | 本次 | 阈值上限 | 占上限 | 状态 | 采样值 |\n'
    printf '| --- | ---: | ---: | ---: | ---: | --- | --- |\n'
    printf '| 冷启动到首帧 | %s ms | %s ms | %s ms | %s%% | %s | %s |\n' "$(format_num "$PERF_COLD_START_BASE_MS")" "$cold_display" "$cold_limit_display" "$cold_ratio" "$cold_status" "$cold_samples_csv"
    printf '| 空闲 RSS（5 秒） | %s MiB | %s MiB | %s MiB | %s%% | %s | %s |\n' "$(format_num "$PERF_IDLE_RSS_BASE_MIB")" "$rss_display" "$rss_limit_display" "$rss_ratio" "$rss_status" "$rss_samples_csv"
    printf '| 发布二进制体积（CGO=0） | %s MiB | %s MiB | %s MiB | %s%% | %s | %s bytes |\n' "$PERF_BINARY_SIZE_BASE_MIB" "$binary_display" "$binary_limit_display" "$binary_ratio" "$binary_status" "$binary_bytes"
    printf '\n> 判定规则：阈值上限 = 基线 × (1 + 相对容忍%%) + 噪声下限；达到上限的 %s%% 记为 WARN，超过上限记为 FAIL（退出码 1）。中位数采样用于过滤单次偶发抖动。\n' "$PERF_WARN_RATIO_PCT"
  } > "$report_md"

  if [[ -n "$json_path" ]]; then
    mkdir -p "$(dirname "$json_path")"
    cat > "$json_path" <<EOF
{
  "generated_at": "$generated_at",
  "commit": "$commit",
  "os": "$(json_escape "$os_arch")",
  "cpu": "$(json_escape "$cpu")",
  "go": "$(json_escape "$go_version")",
  "runner": "$(json_escape "$runner")",
  "samples": $sample_count,
  "overall": "$overall_status",
  "metrics": {
    "cold_start_ms": {
      "baseline": $PERF_COLD_START_BASE_MS,
      "samples": $(json_array_from_spaces "$cold_samples"),
      "median": $PERF_COLD_START_MS,
      "limit": $cold_limit,
      "usage_pct": $cold_ratio,
      "status": "$cold_status"
    },
    "idle_rss_mib": {
      "baseline": $PERF_IDLE_RSS_BASE_MIB,
      "samples": $(json_array_from_spaces "$rss_samples"),
      "median": $PERF_IDLE_RSS_MIB,
      "limit": $rss_limit,
      "usage_pct": $rss_ratio,
      "status": "$rss_status"
    },
    "binary_size_mib": {
      "baseline": $PERF_BINARY_SIZE_BASE_MIB,
      "bytes": $binary_bytes,
      "median": $PERF_BINARY_SIZE_MIB,
      "limit": $binary_limit,
      "usage_pct": $binary_ratio,
      "status": "$binary_status"
    }
  }
}
EOF
  fi

  if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
    cat "$report_md" >> "$GITHUB_STEP_SUMMARY"
    printf '\n' >> "$GITHUB_STEP_SUMMARY"
  fi

  echo "perf-gate: $overall_status"
  echo "  cold_start: ${cold_display}ms / limit ${cold_limit_display}ms (${cold_status})"
  echo "  idle_rss:   ${rss_display}MiB / limit ${rss_limit_display}MiB (${rss_status})"
  echo "  binary:     ${binary_display}MiB / limit ${binary_limit_display}MiB (${binary_status})"
  echo "  report:     ${report_md}"

  if [[ "$overall_status" == "FAIL" && "$soft" != "1" ]]; then
    exit 1
  fi
}

cmd_report() {
  local baseline="$ROOT/packaging/perf-baseline.env"
  local metrics="" out_dir="" report_md="" json_path="" soft=0
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --baseline) baseline="${2:?--baseline needs a value}"; shift 2 ;;
      --metrics) metrics="${2:?--metrics needs a value}"; shift 2 ;;
      --out-dir) out_dir="${2:?--out-dir needs a value}"; shift 2 ;;
      --report) report_md="${2:?--report needs a value}"; shift 2 ;;
      --json) json_path="${2:?--json needs a value}"; shift 2 ;;
      --soft) soft=1; shift ;;
      -h|--help) usage; exit 0 ;;
      *) die "report: unknown argument: $1" ;;
    esac
  done
  [[ -n "$metrics" ]] || die "report: --metrics is required"
  write_report "$baseline" "$metrics" "$out_dir" "$report_md" "$json_path" "$soft"
}

cmd_run() {
  local baseline="$ROOT/packaging/perf-baseline.env"
  local binary="" samples="" idle_wait="" out_dir="$ROOT/perf-report"
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --baseline) baseline="${2:?--baseline needs a value}"; shift 2 ;;
      --binary) binary="${2:?--binary needs a value}"; shift 2 ;;
      --samples) samples="${2:?--samples needs a value}"; shift 2 ;;
      --idle-wait) idle_wait="${2:?--idle-wait needs a value}"; shift 2 ;;
      --out-dir) out_dir="${2:?--out-dir needs a value}"; shift 2 ;;
      -h|--help) usage; exit 0 ;;
      *) die "run: unknown argument: $1" ;;
    esac
  done

  load_baseline "$baseline"
  [[ -n "$samples" ]] || samples="${PERF_SAMPLES:-3}"
  [[ -n "$idle_wait" ]] || idle_wait="${PERF_IDLE_RSS_WAIT_SECONDS:-5}"
  is_uint "$samples" || die "--samples must be a positive integer, got: $samples"
  [[ "$samples" -ge 1 ]] || die "--samples must be >= 1"
  is_uint "$idle_wait" || die "--idle-wait must be a non-negative integer, got: $idle_wait"

  if [[ -z "$binary" ]]; then
    echo "==> Building release binary (CGO_ENABLED=0, -trimpath -s -w)..."
    CGO_ENABLED=0 make -C "$ROOT" build >&2
    binary="$ROOT/bin/sonar"
  else
    case "$binary" in
      /*) ;;
      *) binary="$PWD/$binary" ;;
    esac
  fi
  [[ -x "$binary" ]] || die "binary is not executable: $binary"

  mkdir -p "$out_dir"
  local binary_bytes binary_mib
  binary_bytes="$(wc -c < "$binary" | tr -d '[:space:]')"
  is_uint "$binary_bytes" || die "failed to stat binary size: $binary"
  if [[ "$binary_bytes" -le 0 ]]; then
    die "binary is empty: $binary"
  fi
  binary_mib="$(awk -v b="$binary_bytes" 'BEGIN { printf "%.3f", b / 1048576 }')"
  echo "==> Binary size: ${binary_bytes} bytes (${binary_mib} MiB)"

  local tmp_root
  tmp_root="$(mktemp -d "${TMPDIR:-/tmp}/sonar-perf-gate.XXXXXX")"
  local own_tmp=1
  cleanup_tmp_root() {
    if [[ "${own_tmp:-0}" == "1" ]]; then
      rm -rf "$tmp_root"
      own_tmp=0
    fi
  }
  trap cleanup_tmp_root EXIT

  local cold_values=() rss_values=()
  local i
  for ((i = 1; i <= samples; i++)); do
    local sample_dir="$tmp_root/sample-$i"
    mkdir -p "$sample_dir"
    local log_path out_path start_epoch pid
    log_path="$(startup_log_for_home "$sample_dir")"
    out_path="$sample_dir/app.log"
    start_epoch="$(date +%s)"
    env HOME="$sample_dir" \
      XDG_CONFIG_HOME="$sample_dir/.config" \
      XDG_DATA_HOME="$sample_dir/.local/share" \
      SONAR_STARTUP_PROFILE=1 \
      "$binary" >"$out_path" 2>&1 &
    pid=$!
    disown "$pid" 2>/dev/null || true

    local ready=0 tries=0
    while [[ "$tries" -lt 300 ]]; do
      if [[ -f "$log_path" ]] && grep -q 'ui[.]first_frame' "$log_path" 2>/dev/null; then
        ready=1
        break
      fi
      if ! kill -0 "$pid" 2>/dev/null; then
        break
      fi
      sleep 0.1
      tries=$((tries + 1))
    done
    if [[ "$ready" -ne 1 ]]; then
      kill -TERM "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
      echo "--- app output (sample $i) ---" >&2
      tail -40 "$out_path" >&2 || true
      echo "--- startup.log (sample $i) ---" >&2
      cat "$log_path" >&2 || true
      die "sample $i did not reach ui.first_frame within 30s"
    fi

    local frame_ms
    frame_ms="$(parse_startup_log "$log_path")" || die "sample $i startup log has no ui.first_frame timing"

    local now remaining
    now="$(date +%s)"
    remaining=$((idle_wait - (now - start_epoch)))
    if [[ "$remaining" -gt 0 ]]; then
      sleep "$remaining"
    fi

    local rss_kb rss_mib
    rss_kb="$(ps -o rss= -p "$pid" 2>/dev/null | tr -d '[:space:]' || true)"
    if ! is_uint "$rss_kb" || [[ "$rss_kb" -le 0 ]]; then
      die "sample $i: failed to read process RSS (pid $pid)"
    fi
    rss_mib="$(awk -v kb="$rss_kb" 'BEGIN { printf "%.2f", kb / 1024 }')"

    kill -TERM "$pid" 2>/dev/null || true
    local term_tries=0
    while kill -0 "$pid" 2>/dev/null && [[ "$term_tries" -lt 30 ]]; do
      sleep 0.1
      term_tries=$((term_tries + 1))
    done
    if kill -0 "$pid" 2>/dev/null; then
      kill -KILL "$pid" 2>/dev/null || true
    fi
    wait "$pid" 2>/dev/null || true

    cold_values+=("$frame_ms")
    rss_values+=("$rss_mib")
    echo "==> Sample $i/$samples: first_frame=${frame_ms}ms idle_rss=${rss_mib}MiB"
  done

  local cold_median rss_median metrics_file
  cold_median="$(median_numbers "${cold_values[@]}")"
  rss_median="$(median_numbers "${rss_values[@]}")"
  metrics_file="$out_dir/metrics.env"
  {
    printf 'PERF_COLD_START_MS=%s\n' "$cold_median"
    printf 'PERF_COLD_START_SAMPLES="%s"\n' "${cold_values[*]}"
    printf 'PERF_IDLE_RSS_MIB=%s\n' "$rss_median"
    printf 'PERF_IDLE_RSS_SAMPLES="%s"\n' "${rss_values[*]}"
    printf 'PERF_BINARY_SIZE_MIB=%s\n' "$binary_mib"
    printf 'PERF_BINARY_SIZE_BYTES=%s\n' "$binary_bytes"
    printf 'PERF_SAMPLE_COUNT=%s\n' "$samples"
    printf 'PERF_IDLE_RSS_WAIT_SECONDS=%s\n' "$idle_wait"
  } > "$metrics_file"

  write_report "$baseline" "$metrics_file" "$out_dir" "" "" "0"
}

cmd="${1:-}"
if [[ $# -gt 0 ]]; then
  shift
fi
case "$cmd" in
  run) cmd_run "$@" ;;
  report) cmd_report "$@" ;;
  median) median_numbers "$@" ;;
  parse-startup-log)
    [[ $# -eq 1 ]] || die "parse-startup-log needs exactly one file"
    parse_startup_log "$1"
    ;;
  -h|--help|help|'') usage ;;
  *) die "unknown command: $cmd" ;;
esac
