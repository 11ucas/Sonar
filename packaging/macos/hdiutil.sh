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
