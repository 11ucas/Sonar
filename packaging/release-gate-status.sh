#!/usr/bin/env bash
# Mirror a Release Gate run's verdict onto the commit statuses required by the
# release pull request. Exits non-zero when the gate did not pass.
set -euo pipefail

REPO="${GITHUB_REPOSITORY:?}"
RUN_ID="${1:?run id}"
SHA="${2:?commit sha}"

run_url="$(gh run view "$RUN_ID" --repo "$REPO" --json url --jq '.url')"
run_conclusion="$(gh run view "$RUN_ID" --repo "$REPO" --json conclusion --jq '.conclusion // "failure"')"

failed=0
seen=" "
while IFS=$'\t' read -r raw_name conclusion url; do
  short_name="${raw_name##* / }"
  case "$short_name" in
    test-and-build|connectivity|macos-native-tags) ;;
    *) continue ;;
  esac
  seen+="$short_name "
  state=failure
  description="Release Gate check failed"
  if [[ "$conclusion" == "success" ]]; then
    state=success
    description="Release Gate check passed"
  else
    failed=1
  fi
  gh api --method POST "repos/$REPO/statuses/$SHA" \
    -f state="$state" \
    -f context="$short_name" \
    -f description="$description" \
    -f target_url="$url" >/dev/null
done < <(gh run view "$RUN_ID" --repo "$REPO" --json jobs --jq '.jobs[] | [.name, (.conclusion // "failure"), .url] | @tsv')

for context in test-and-build connectivity macos-native-tags; do
  if [[ "$seen" != *" $context "* ]]; then
    echo "Missing Release Gate job $context" >&2
    gh api --method POST "repos/$REPO/statuses/$SHA" \
      -f state=failure \
      -f context="$context" \
      -f description="Release Gate did not report this check" \
      -f target_url="$run_url" >/dev/null
    failed=1
  fi
done

if [[ "$run_conclusion" == "success" && "$failed" -eq 0 ]]; then
  for context in pr-gate release-gate; do
    gh api --method POST "repos/$REPO/statuses/$SHA" \
      -f state=success \
      -f context="$context" \
      -f description="Full unit tests + multi-system E2E + Pre-version passed" \
      -f target_url="$run_url" >/dev/null
  done
  exit 0
fi

for context in pr-gate release-gate; do
  gh api --method POST "repos/$REPO/statuses/$SHA" \
    -f state=failure \
    -f context="$context" \
    -f description="Release Gate failed (blocked from merging)" \
    -f target_url="$run_url" >/dev/null
done
exit 1
