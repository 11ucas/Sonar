#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/packaging/resolve-base-ref.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

export GIT_AUTHOR_NAME="Test"
export GIT_AUTHOR_EMAIL="test@example.com"
export GIT_COMMITTER_NAME="Test"
export GIT_COMMITTER_EMAIL="test@example.com"

assert_eq() {
  local label="$1" got="$2" want="$3"
  if [[ "$got" != "$want" ]]; then
    echo "FAIL [$label]: got '$got', want '$want'" >&2
    exit 1
  fi
}

commit_file() {
  local repo="$1" file="$2" content="$3" msg="$4"
  printf '%s\n' "$content" > "$repo/$file"
  git -C "$repo" add "$file"
  git -C "$repo" commit -q -m "$msg"
}

init_repo() {
  local dir="$1"
  mkdir -p "$dir"
  git -C "$dir" init -q -b main
  commit_file "$dir" base.txt "m1" "M1: base"
  git -C "$dir" update-ref refs/remotes/origin/main HEAD
}

# 1. main == release/v1.0 -> keep configured release/v1.0
r1="$tmp/t1"
init_repo "$r1"
git -C "$r1" update-ref refs/remotes/origin/release/v1.0 HEAD
git -C "$r1" checkout -q -b feat/new-work
commit_file "$r1" f.txt "1" "work"
got="$("$SCRIPT" --repo-dir "$r1" --configured release/v1.0 --head HEAD)"
assert_eq "main==rel keeps configured" "$got" "release/v1.0"

# Also verify configured==main always returns main.
got="$("$SCRIPT" --repo-dir "$r1" --configured main --head HEAD)"
assert_eq "configured==main" "$got" "main"

# 2. main fork at common base while release/v1.0 is ahead -> resolves to main
r2="$tmp/t2"
init_repo "$r2"
m1="$(git -C "$r2" rev-parse HEAD)"
git -C "$r2" checkout -q -b release/v1.0 "$m1"
commit_file "$r2" v1.txt "r1" "R1: v1 work"
git -C "$r2" update-ref refs/remotes/origin/release/v1.0 HEAD
git -C "$r2" checkout -q -b fix/hotfix-at-m1 "$m1"
commit_file "$r2" fix.txt "fix" "hotfix from M1"
got="$("$SCRIPT" --repo-dir "$r2" --configured release/v1.0 --head HEAD)"
assert_eq "main fork at common base" "$got" "main"

# 3. main fork after main advances ahead of release/v1.0 -> resolves to main
r3="$tmp/t3"
init_repo "$r3"
m1="$(git -C "$r3" rev-parse HEAD)"
git -C "$r3" checkout -q -b release/v1.0 "$m1"
commit_file "$r3" v1.txt "r1" "R1: v1 work"
git -C "$r3" update-ref refs/remotes/origin/release/v1.0 HEAD
git -C "$r3" checkout -q main
commit_file "$r3" m2.txt "m2" "M2: main advances"
git -C "$r3" update-ref refs/remotes/origin/main HEAD
git -C "$r3" checkout -q -b fix/hotfix-at-m2 main
commit_file "$r3" fix.txt "fix" "hotfix from M2"
got="$("$SCRIPT" --repo-dir "$r3" --configured release/v1.0 --head HEAD)"
assert_eq "main fork after main advances ahead of rel" "$got" "main"

# 4. release/v1.0 fork ahead of main -> keeps release/v1.0
r4="$tmp/t4"
init_repo "$r4"
m1="$(git -C "$r4" rev-parse HEAD)"
git -C "$r4" checkout -q -b release/v1.0 "$m1"
commit_file "$r4" v1.txt "r1" "R1: v1 work"
git -C "$r4" update-ref refs/remotes/origin/release/v1.0 HEAD
git -C "$r4" checkout -q main
commit_file "$r4" m2.txt "m2" "M2: main advances"
git -C "$r4" update-ref refs/remotes/origin/main HEAD
git -C "$r4" checkout -q -b feat/v1-feature release/v1.0
commit_file "$r4" v1b.txt "v1b" "v1 feature"
got="$("$SCRIPT" --repo-dir "$r4" --configured release/v1.0 --head HEAD)"
assert_eq "rel fork ahead of main" "$got" "release/v1.0"

# 5. release/v1.0 has merged main (sync commit R2 = merge(R1, M2)):
#    - a branch off M2 (main) still resolves to main
#    - a branch off R2 (release/v1.0) still resolves to release/v1.0
git -C "$r4" checkout -q release/v1.0
git -C "$r4" merge -q --no-edit main
git -C "$r4" update-ref refs/remotes/origin/release/v1.0 HEAD
git -C "$r4" checkout -q -b fix/hotfix-post-sync main
commit_file "$r4" fix2.txt "fix2" "hotfix from M2 post-sync"
got="$("$SCRIPT" --repo-dir "$r4" --configured release/v1.0 --head HEAD)"
assert_eq "main fork post-sync" "$got" "main"

git -C "$r4" checkout -q -b feat/v1-post-sync release/v1.0
commit_file "$r4" v1c.txt "v1c" "v1 work post-sync"
got="$("$SCRIPT" --repo-dir "$r4" --configured release/v1.0 --head HEAD)"
assert_eq "rel fork post-sync" "$got" "release/v1.0"

echo "resolve-base-ref_test: ok"
