import assert from "node:assert/strict";
import test from "node:test";
import { buildReleaseSet, toReleaseInfo } from "./releases-core.mjs";

function release(tag, options = {}) {
  const {
    prerelease = false,
    draft = false,
    published = "2026-12-20T00:00:00Z",
    assets = [],
  } = options;
  return {
    tag_name: tag,
    prerelease,
    draft,
    html_url: `https://github.com/11ucas/Sonar/releases/tag/${tag}`,
    published_at: published,
    created_at: published,
    assets: assets.map((name) => ({ name })),
  };
}

test("toReleaseInfo maps GitHub release fields and strips the v prefix", () => {
  const info = toReleaseInfo(
    release("v0.4.9-rc.abe9ad0", {
      prerelease: true,
      assets: ["SHA256SUMS.txt", "Sonar-0.4.9-rc.abe9ad0-android.apk"],
    }),
  );
  assert.deepEqual(info, {
    tag: "v0.4.9-rc.abe9ad0",
    version: "0.4.9-rc.abe9ad0",
    prerelease: true,
    htmlUrl: "https://github.com/11ucas/Sonar/releases/tag/v0.4.9-rc.abe9ad0",
    assets: ["SHA256SUMS.txt", "Sonar-0.4.9-rc.abe9ad0-android.apk"],
  });
});

test("buildReleaseSet uses the newest release for latest and /releases/latest for stable", () => {
  const set = buildReleaseSet({
    latestStable: release("v0.4.8"),
    recent: [
      release("v0.4.9-rc.abe9ad0", { prerelease: true, published: "2026-12-21T11:52:16Z" }),
      release("v0.4.8", { published: "2026-12-19T15:38:14Z" }),
    ],
  });
  assert.equal(set.latest.version, "0.4.9-rc.abe9ad0");
  assert.equal(set.latest.prerelease, true);
  assert.equal(set.stable.version, "0.4.8");
});

test("buildReleaseSet finds stable outside the recent window fallback", () => {
  const set = buildReleaseSet({
    latestStable: release("v0.4.8"),
    recent: [release("v0.4.9-rc.abe9ad0", { prerelease: true })],
  });
  assert.equal(set.stable.version, "0.4.8");
});

test("buildReleaseSet falls back to newest non-prerelease when /releases/latest is null", () => {
  const set = buildReleaseSet({
    latestStable: null,
    recent: [
      release("v0.4.9-rc.abe9ad0", { prerelease: true, published: "2026-12-21T11:52:16Z" }),
      release("v0.4.8", { published: "2026-12-19T15:38:14Z" }),
      release("v0.4.7", { published: "2026-12-18T16:23:05Z" }),
    ],
  });
  assert.equal(set.latest.version, "0.4.9-rc.abe9ad0");
  assert.equal(set.stable.version, "0.4.8");
});

test("buildReleaseSet ignores drafts and sorts by published time", () => {
  const set = buildReleaseSet({
    latestStable: release("v0.4.8"),
    recent: [
      release("v0.4.9-rc.draft", { prerelease: true, draft: true, published: "2026-12-22T00:00:00Z" }),
      release("v0.4.9-rc.old", { prerelease: true, published: "2026-12-20T00:00:00Z" }),
      release("v0.4.9-rc.new", { prerelease: true, published: "2026-12-21T00:00:00Z" }),
    ],
  });
  assert.equal(set.latest.version, "0.4.9-rc.new");
});

test("buildReleaseSet throws when there are no published releases", () => {
  assert.throws(() => buildReleaseSet({ latestStable: null, recent: [] }), /no published release/);
});

test("buildReleaseSet throws when no stable release exists", () => {
  assert.throws(
    () =>
      buildReleaseSet({
        latestStable: null,
        recent: [release("v0.4.9-rc.abe9ad0", { prerelease: true })],
      }),
    /no stable release/,
  );
});
