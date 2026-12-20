import { copyFileSync, existsSync, mkdirSync, statSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const websiteDir = path.resolve(__dirname, "..");
const repoRoot = path.resolve(websiteDir, "..");

const MEDIA_FILES = [
  "hero.mp4",
  "hero-poster.jpg",
  "01-platforms.png",
  "02-search.mp4",
  "02-search-poster.jpg",
  "03-preview.mp4",
  "03-preview-poster.jpg",
  "04-devices.mp4",
  "04-devices-poster.jpg",
  "04-storage-presets.png",
  "04-storage-browse.png",
  "05-git.mp4",
  "05-git-poster.jpg",
  "06-space.mp4",
  "06-space-poster.jpg",
  "07-tags.png",
];

for (const lang of ["zh", "en"]) {
  const srcDir = path.join(repoRoot, "docs", "readme", lang);
  const destDir = path.join(websiteDir, "public", "media", lang);
  mkdirSync(destDir, { recursive: true });
  for (const file of MEDIA_FILES) {
    const src = path.join(srcDir, file);
    const dest = path.join(destDir, file);
    if (!existsSync(src)) {
      console.warn(`[assets] missing ${path.relative(repoRoot, src)}`);
      continue;
    }
    const needsCopy =
      !existsSync(dest) ||
      statSync(dest).size !== statSync(src).size ||
      statSync(dest).mtimeMs < statSync(src).mtimeMs;
    if (needsCopy) copyFileSync(src, dest);
  }
}
console.log("[assets] synced website media from docs/readme");
