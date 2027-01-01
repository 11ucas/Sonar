#!/usr/bin/env bash
# Resolves the effective target base branch for a feature/fix branch when
# RELEASE_BASE points to a long-lived integration branch (e.g. release/v1.0)
# while hotfix PRs are still branched directly from main.
#
# Rules:
#   - If configured == default (default: main), emit default.
#   - If remote/default and remote/configured point to the same commit, emit
#     configured so a newly created integration branch stays the default target.
#   - Otherwise, compute merge-base(remote/configured, head). If that merge base
#     is an ancestor of remote/default, head contains zero commits unique to
#     remote/configured (it forked from main, before or after main advanced), so
#     emit default. Otherwise head forked from remote/configured, so emit
#     configured.
set -euo pipefail

ROOT="${SONAR_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"
configured="main"
default_ref="main"
remote="origin"
head="HEAD"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --repo-dir)
      ROOT="${2:?--repo-dir needs a path}"
      shift 2
      ;;
    --configured)
      configured="${2:-}"
      shift 2
      ;;
    --default)
      default_ref="${2:?--default needs a ref}"
      shift 2
      ;;
    --remote)
      remote="${2:?--remote needs a name}"
      shift 2
      ;;
    --head)
      head="${2:?--head needs a rev}"
      shift 2
      ;;
    *)
      echo "resolve-base-ref: unknown argument: $1" >&2
      exit 2
      ;;
  esac
done

if [[ -z "$configured" || "$configured" == "$default_ref" ]]; then
  printf '%s\n' "$default_ref"
  exit 0
fi

default_sha="$(git -C "$ROOT" rev-parse --verify --quiet "${remote}/${default_ref}^{commit}" || true)"
configured_sha="$(git -C "$ROOT" rev-parse --verify --quiet "${remote}/${configured}^{commit}" || true)"
head_sha="$(git -C "$ROOT" rev-parse --verify --quiet "${head}^{commit}" || true)"

if [[ -z "$default_sha" ]]; then
  echo "resolve-base-ref: missing ref ${remote}/${default_ref}" >&2
  exit 1
fi
if [[ -z "$configured_sha" ]]; then
  echo "resolve-base-ref: missing ref ${remote}/${configured}" >&2
  exit 1
fi
if [[ -z "$head_sha" ]]; then
  echo "resolve-base-ref: missing rev ${head}" >&2
  exit 1
fi

if [[ "$default_sha" == "$configured_sha" ]]; then
  printf '%s\n' "$configured"
  exit 0
fi

mb_rel="$(git -C "$ROOT" merge-base "$configured_sha" "$head_sha" 2>/dev/null || true)"
if [[ -n "$mb_rel" ]] && git -C "$ROOT" merge-base --is-ancestor "$mb_rel" "$default_sha"; then
  printf '%s\n' "$default_ref"
else
  printf '%s\n' "$configured"
fi
