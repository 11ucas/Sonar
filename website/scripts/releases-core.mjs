export const REPO = "11ucas/Sonar";

/**
 * Convert a GitHub Releases API object into the ReleaseInfo shape rendered by
 * the website. Keep this module dependency-free so it can be unit tested and
 * reused by scripts/sync-releases.mjs.
 */
export function toReleaseInfo(item) {
  if (!item || typeof item.tag_name !== "string" || item.tag_name.trim() === "") {
    throw new Error("release is missing tag_name");
  }
  const tag = item.tag_name;
  return {
    tag,
    version: tag.replace(/^v/i, ""),
    prerelease: Boolean(item.prerelease),
    htmlUrl:
      typeof item.html_url === "string" && item.html_url !== ""
        ? item.html_url
        : `https://github.com/${REPO}/releases/tag/${encodeURIComponent(tag)}`,
    assets: Array.isArray(item.assets)
      ? item.assets
          .map((asset) => asset && asset.name)
          .filter((name) => typeof name === "string" && name !== "")
      : [],
  };
}

function publishedTime(item) {
  return Date.parse(item.published_at ?? item.created_at ?? "") || 0;
}

/**
 * Build the { latest, stable } release set shown on the site.
 *
 * - latest: newest published release from the releases list (usually a
 *   Pre-version candidate).
 * - stable: release returned by /releases/latest, falling back to the newest
 *   non-prerelease entry in the list.
 */
export function buildReleaseSet({ latestStable = null, recent = [] } = {}) {
  const usable = (Array.isArray(recent) ? recent : [])
    .filter(
      (item) =>
        item &&
        !item.draft &&
        typeof item.tag_name === "string" &&
        item.tag_name !== "",
    )
    .sort((a, b) => publishedTime(b) - publishedTime(a));

  const stableItem =
    latestStable && !latestStable.draft && latestStable.tag_name
      ? latestStable
      : usable.find((item) => !item.prerelease);

  const latestItem = usable[0] ?? stableItem;
  if (!latestItem) {
    throw new Error("no published release found");
  }
  if (!stableItem) {
    throw new Error("no stable release found");
  }
  return {
    latest: toReleaseInfo(latestItem),
    stable: toReleaseInfo(stableItem),
  };
}
