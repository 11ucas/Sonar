#!/usr/bin/env bash
# Retry hdiutil operations that fail transiently due to disk-image resource contention.

hdiutil_is_transient_error() {
  local output="$1" nocase=0 result=1
  if shopt -q nocasematch; then
    nocase=1
  else
    shopt -s nocasematch
  fi
  case "$output" in
    *"resource temporarily unavailable"*|*"temporarily unavailable"*|*"resource busy"*|*"device busy"*|*"operation timed out"*|*"try again"*)
      result=0
      ;;
  esac
  if [[ "$nocase" == "0" ]]; then
    shopt -u nocasematch
  fi
  return "$result"
}

hdiutil_retry() {
  local max_attempts="${SONAR_HDIUTIL_MAX_ATTEMPTS:-6}"
  local delay="${SONAR_HDIUTIL_RETRY_DELAY:-2}"
  local attempt=1 output="" status=0

  if ! [[ "$max_attempts" =~ ^[0-9]+$ ]] || [[ "$max_attempts" -lt 1 ]]; then
    max_attempts=6
  fi
  if ! [[ "$delay" =~ ^[0-9]+$ ]]; then
    delay=2
  fi

  while true; do
    status=0
    output="$(hdiutil "$@" 2>&1)" || status=$?
    if [[ "$status" -eq 0 ]]; then
      [[ -z "$output" ]] || printf '%s\n' "$output"
      return 0
    fi
    if [[ "$attempt" -ge "$max_attempts" ]] || ! hdiutil_is_transient_error "$output"; then
      [[ -z "$output" ]] || printf '%s\n' "$output" >&2
      return "$status"
    fi
    printf 'hdiutil %s failed transiently (attempt %d/%d): %s\n' "$*" "$attempt" "$max_attempts" "$output" >&2
    if [[ "$attempt" -lt "$max_attempts" ]]; then
      [[ "$delay" -eq 0 ]] || sleep "$delay"
      delay=$((delay * 2))
      if [[ "$delay" -gt 30 ]]; then
        delay=30
      fi
    fi
    attempt=$((attempt + 1))
  done
}

# Serialize hdiutil critical sections across concurrent processes (such as
# parallel arm64/amd64 macOS DMG creation) using an atomic mkdir lock when
# SONAR_HDIUTIL_LOCK_DIR is set.
hdiutil_with_lock() {
  local lock_dir="${SONAR_HDIUTIL_LOCK_DIR:-}"
  if [[ -z "$lock_dir" ]]; then
    "$@"
    return $?
  fi

  local timeout="${SONAR_HDIUTIL_LOCK_TIMEOUT:-300}"
  local poll_delay="${SONAR_HDIUTIL_LOCK_POLL_DELAY:-1}"
  local waited=0
  local lock_parent
  lock_parent="$(dirname "$lock_dir")"
  mkdir -p "$lock_parent"

  if ! [[ "$timeout" =~ ^[0-9]+$ ]] || [[ "$timeout" -lt 1 ]]; then
    timeout=300
  fi

  while ! mkdir "$lock_dir" 2>/dev/null; do
    if [[ -f "$lock_dir/pid" ]]; then
      local owner_pid=""
      owner_pid="$(cat "$lock_dir/pid" 2>/dev/null || true)"
      if [[ "$owner_pid" =~ ^[0-9]+$ ]] && ! kill -0 "$owner_pid" 2>/dev/null; then
        rm -rf "$lock_dir" 2>/dev/null || true
        continue
      fi
    fi
    if [[ "$waited" -ge "$timeout" ]]; then
      echo "hdiutil_with_lock: timed out after ${timeout}s waiting for lock $lock_dir" >&2
      return 1
    fi
    sleep "$poll_delay"
    waited=$((waited + 1))
  done

  local owner_token="$$.${RANDOM:-0}"
  printf '%s\n' "$$" > "$lock_dir/pid.tmp" 2>/dev/null && mv -f "$lock_dir/pid.tmp" "$lock_dir/pid" 2>/dev/null || true
  printf '%s\n' "$owner_token" > "$lock_dir/owner" 2>/dev/null || true

  local status=0
  (
    _hdiutil_release_lock() {
      local current_owner=""
      current_owner="$(cat "$lock_dir/owner" 2>/dev/null || true)"
      if [[ "$current_owner" == "$owner_token" ]]; then
        rm -rf "$lock_dir" 2>/dev/null || true
      fi
    }
    trap _hdiutil_release_lock EXIT
    "$@"
  ) || status=$?
  return "$status"
}
