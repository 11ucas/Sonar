#!/usr/bin/env bash
# Keep the release/next pull request aligned with main.
# Merging that pull request updates CHANGELOG.md, which publishes the stable release.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
REPO="${GITHUB_REPOSITORY:?}"

git fetch origin --tags --force --quiet

if [[ -n "${RELEASE_BEFORE:-}" && "$RELEASE_BEFORE" != "0000000000000000000000000000000000000000" ]]; then
  if git cat-file -e "${RELEASE_BEFORE}^{commit}" 2>/dev/null && git diff --name-only "$RELEASE_BEFORE" HEAD | grep -qx 'CHANGELOG.md'; then
    echo "This push updates CHANGELOG.md, so it is the release merge."
    exit 0
  fi
fi

latest_stable_tag() {
  git tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true
}

close_release_pr() {
  local number
  number="$(gh pr list --repo "$REPO" --head release/next --base main --state open --json number --jq '.[0].number // empty')"
  if [[ -n "$number" ]]; then
    gh pr close "$number" --repo "$REPO" --comment "没有待发布的变更，先关掉。有新的 changeset 合进 main 后会重新打开。"
  fi
  git push origin --delete release/next >/dev/null 2>&1 || true
}

BASE="$(latest_stable_tag)"
PENDING_STATUS=0
NOTES="$(./packaging/changesets.sh pending --base "$BASE" --head HEAD --repo "$REPO")" || PENDING_STATUS=$?
if [[ "$PENDING_STATUS" -eq 2 ]]; then
  close_release_pr
  echo "No unreleased changesets."
  exit 0
fi
[[ "$PENDING_STATUS" -eq 0 ]]

VERSION="$(./packaging/next-version.sh main)"
WORKDIR="$(mktemp -d)"
rmdir "$WORKDIR"
cleanup() {
  git worktree remove --force "$WORKDIR" >/dev/null 2>&1 || true
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

MAIN_SHA="$(git rev-parse HEAD)"
git worktree add --detach "$WORKDIR" "$MAIN_SHA" >/dev/null
./packaging/changesets.sh changelog --base "$BASE" --head "$MAIN_SHA" --version "$VERSION" --repo "$REPO" > "$WORKDIR/CHANGELOG.md"
git -C "$WORKDIR" checkout -B release/next >/dev/null
git -C "$WORKDIR" add CHANGELOG.md
if git -C "$WORKDIR" diff --cached --quiet; then
  echo "CHANGELOG.md already matches main."
  exit 0
fi

git -C "$WORKDIR" -c user.name="github-actions[bot]" -c user.email="41898282+github-actions[bot]@users.noreply.github.com" commit -m "Release v${VERSION}" >/dev/null
git -C "$WORKDIR" push --force origin HEAD:release/next

BODY_FILE="$(mktemp)"
{
  printf '合并这个 PR 会发布 **v%s**。\n\n' "$VERSION"
  printf '%s\n\n' "之后合进 main 的变更会自动写进这个 PR。这一批齐了再合并。"
  printf '## 更新\n\n'
  printf '%s\n' "$NOTES"
} > "$BODY_FILE"

EXISTING="$(gh pr list --repo "$REPO" --head release/next --base main --state open --json number --jq '.[0].number // empty')"
if [[ -n "$EXISTING" ]]; then
  gh pr edit "$EXISTING" --repo "$REPO" --title "Release v${VERSION}" --body-file "$BODY_FILE"
  echo "Updated PR #$EXISTING"
else
  gh pr create --repo "$REPO" --base main --head release/next --title "Release v${VERSION}" --body-file "$BODY_FILE"
fi
rm -f "$BODY_FILE"

# The push above uses GITHUB_TOKEN, which does not start push workflows.
# A workflow_dispatch run executes on this commit, but its jobs do not count
# toward main's required checks. Copy each required result onto the commit as
# a status. The ruleset reads those statuses. actions:write and statuses:write
# are granted in release-pr.yml.
SHA="$(git -C "$WORKDIR" rev-parse HEAD)"
gh workflow run ci.yml --repo "$REPO" --ref release/next

run_id=""
for _ in $(seq 1 30); do
  run_id="$(gh run list --repo "$REPO" --workflow ci.yml --branch release/next --commit "$SHA" --event workflow_dispatch --limit 1 --json databaseId --jq '.[0].databaseId // empty')"
  [[ -n "$run_id" ]] && break
  sleep 5
done
if [[ -z "$run_id" ]]; then
  echo "CI run for $SHA did not start." >&2
  exit 1
fi

for context in test-and-build connectivity macos-native-tags; do
  gh api --method POST "repos/$REPO/statuses/$SHA" \
    -f state=pending \
    -f context="$context" \
    -f description="CI running" >/dev/null
done

gh run watch "$run_id" --repo "$REPO" --exit-status || true

failed=0
seen=" "
while IFS=$'\t' read -r name conclusion url; do
  case "$name" in
    test-and-build|connectivity|macos-native-tags) ;;
    *) continue ;;
  esac
  seen+="$name "
  state=failure
  description="CI failed"
  if [[ "$conclusion" == "success" ]]; then
    state=success
    description="CI passed"
  else
    failed=1
  fi
  gh api --method POST "repos/$REPO/statuses/$SHA" \
    -f state="$state" \
    -f context="$name" \
    -f description="$description" \
    -f target_url="$url" >/dev/null
done < <(gh run view "$run_id" --repo "$REPO" --json jobs --jq '.jobs[] | [.name, (.conclusion // "pending"), .url] | @tsv')

for context in test-and-build connectivity macos-native-tags; do
  if [[ "$seen" != *" $context "* ]]; then
    echo "Missing CI job $context" >&2
    gh api --method POST "repos/$REPO/statuses/$SHA" \
      -f state=failure \
      -f context="$context" \
      -f description="CI did not report this check" >/dev/null
    failed=1
  fi
done
if [[ "$failed" -ne 0 ]]; then
  exit 1
fi
