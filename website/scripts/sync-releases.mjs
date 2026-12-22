import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { buildReleaseSet, REPO } from "./releases-core.mjs";

const websiteDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const baselinePath = path.join(websiteDir, "src", "lib", "releases.baseline.json");
const generatedPath = path.join(websiteDir, "src", "generated", "releases.json");
const publicPath = path.join(websiteDir, "public", "releases.json");

const TOKEN = process.env.GITHUB_TOKEN || process.env.GH_TOKEN || "";

function warn(message) {
  if (process.env.GITHUB_ACTIONS === "true") {
    console.warn(`::warning title=release sync::${message}`);
  } else {
    console.warn(`[releases] ${message}`);
  }
}

async function api(pathname) {
  const response = await fetch(`https://api.github.com/repos/${REPO}${pathname}`, {
    headers: {
      Accept: "application/vnd.github+json",
      "X-GitHub-Api-Version": "2022-11-28",
      ...(TOKEN ? { Authorization: `Bearer ${TOKEN}` } : {}),
    },
    signal: AbortSignal.timeout(15000),
  });
  if (response.status === 404) return null;
  if (!response.ok) {
    throw new Error(`GitHub API ${pathname} returned ${response.status} ${response.statusText}`);
  }
  return response.json();
}

async function loadRemoteReleaseSet() {
  const [latestStable, recent] = await Promise.all([
    api("/releases/latest"),
    api("/releases?per_page=20"),
  ]);
  if (!Array.isArray(recent)) {
    throw new Error("GitHub releases list was not an array");
  }
  return buildReleaseSet({ latestStable, recent });
}

function loadBaseline() {
  return JSON.parse(readFileSync(baselinePath, "utf8"));
}

function writeReleaseSet(releaseSet) {
  const json = `${JSON.stringify(releaseSet, null, 2)}\n`;
  mkdirSync(path.dirname(generatedPath), { recursive: true });
  writeFileSync(generatedPath, json);
  writeFileSync(publicPath, json);
}

async function main() {
  let releaseSet;
  let source = "GitHub API";
  try {
    releaseSet = await loadRemoteReleaseSet();
  } catch (error) {
    const reason = error instanceof Error ? error.message : String(error);
    warn(`无法从 GitHub 同步 Release 数据，回退到仓库 baseline：${reason}`);
    releaseSet = loadBaseline();
    source = "baseline";
  }
  writeReleaseSet(releaseSet);
  console.log(
    `[releases] ${source}: latest=${releaseSet.latest.version} stable=${releaseSet.stable.version}`,
  );
}

main().catch((error) => {
  // Never fail the website build because release data could not be refreshed.
  const reason = error instanceof Error ? error.message : String(error);
  warn(`写入 Release 数据失败，使用仓库 baseline：${reason}`);
  writeReleaseSet(loadBaseline());
});
