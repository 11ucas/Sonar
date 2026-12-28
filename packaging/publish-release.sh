#!/usr/bin/env bash
# Publish a draft Pre-version GitHub Release after all assets are uploaded.
# The repository enables immutable releases, so assets can only be uploaded
# while the release is a draft; publish it only after uploads succeed.
set -euo pipefail

REPO="${GITHUB_REPOSITORY:?}"
TAG="${1:?usage: publish-release.sh <tag>}"

gh release edit "$TAG" --repo "$REPO" --draft=false --prerelease=true --latest=false
