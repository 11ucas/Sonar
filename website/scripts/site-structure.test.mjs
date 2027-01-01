import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const websiteDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const repoRoot = path.resolve(websiteDir, "..");

const MEDIA_ASSETS = [
  "hero.mp4",
  "hero-poster.jpg",
  "04-devices.mp4",
  "04-devices-poster.jpg",
  "03-preview.mp4",
  "03-preview-poster.jpg",
  "02-search.mp4",
  "02-search-poster.jpg",
  "v1-mcp.jpg",
];

test("localized home, MCP and 404 routes exist", () => {
  for (const relative of [
    "src/app/(zh)/page.tsx",
    "src/app/(zh)/mcp/page.tsx",
    "src/app/(en)/en/page.tsx",
    "src/app/(en)/en/mcp/page.tsx",
    "src/app/not-found.tsx",
    "src/components/site/site-shell.tsx",
    "src/components/site/product-video.tsx",
  ]) {
    assert.ok(existsSync(path.join(websiteDir, relative)), `missing route ${relative}`);
  }
});

test("the quiet-stage site does not pull legacy animation or component libraries", () => {
  const pkg = JSON.parse(readFileSync(path.join(websiteDir, "package.json"), "utf8"));
  const deps = { ...pkg.dependencies, ...pkg.devDependencies };
  for (const name of [
    "framer-motion",
    "tailwindcss",
    "lucide-react",
    "mini-svg-data-uri",
    "tailwind-merge",
    "clsx",
  ]) {
    assert.equal(deps[name], undefined, `unexpected dependency ${name}`);
  }
  for (const name of Object.keys(deps)) {
    assert.ok(!name.startsWith("@radix-ui/"), `unexpected dependency ${name}`);
  }

  const walk = (dir) => {
    const files = [];
    for (const entry of readdirSync(dir)) {
      const full = path.join(dir, entry);
      if (statSync(full).isDirectory()) files.push(...walk(full));
      else if (/\.(ts|tsx)$/.test(entry)) files.push(full);
    }
    return files;
  };
  for (const file of walk(path.join(websiteDir, "src"))) {
    const source = readFileSync(file, "utf8");
    assert.doesNotMatch(source, /from ["'](framer-motion|@radix-ui\/|lucide-react|tailwind-merge|clsx)/, file);
  }
});

test("every landing recording, poster, and capture exists for both languages", () => {
  const script = readFileSync(path.join(websiteDir, "scripts/sync-assets.mjs"), "utf8");
  for (const file of MEDIA_ASSETS) {
    assert.ok(script.includes(`"${file}"`), `sync-assets is missing ${file}`);
    for (const lang of ["zh", "en"]) {
      assert.ok(
        existsSync(path.join(repoRoot, "docs/readme", lang, file)),
        `missing docs/readme/${lang}/${file}`,
      );
    }
  }
});

test("localized social cards and crawl files are present", () => {
  for (const relative of ["public/og/zh.png", "public/og/en.png"]) {
    const file = path.join(websiteDir, relative);
    assert.ok(existsSync(file), `missing ${relative}`);
    assert.ok(statSync(file).size > 10_000, `${relative} looks empty`);
  }
  for (const relative of ["public/robots.txt", "public/sitemap.xml"]) {
    assert.ok(existsSync(path.join(websiteDir, relative)), `missing ${relative}`);
  }
  const sitemap = readFileSync(path.join(websiteDir, "public/sitemap.xml"), "utf8");
  for (const loc of [
    "https://mysonar.app/",
    "https://mysonar.app/en/",
    "https://mysonar.app/mcp/",
    "https://mysonar.app/en/mcp/",
  ]) {
    assert.ok(sitemap.includes(`<loc>${loc}</loc>`), `sitemap is missing ${loc}`);
  }
});

test("public copy reflects Sonar 1.0 facts", () => {
  const source = readFileSync(path.join(websiteDir, "src/lib/content.ts"), "utf8");
  for (const fact of ["Apache-2.0", "TestFlight", "Sonar Connect", "MCP", "Mount"]) {
    assert.ok(source.includes(fact), `content is missing ${fact}`);
  }
  assert.ok(!/MIT 开源|MIT licensed|MIT License/.test(source), "stale MIT license copy");
});

test("home keeps the quiet-stage order with no extra section or ripple decoration", () => {
  const homePage = readFileSync(
    path.join(websiteDir, "src/components/home/home-page.tsx"),
    "utf8",
  );
  const order = [
    "<HeroSection",
    "<FeatureStories",
    "<PerformanceSection",
    "<DownloadSection",
  ].map((needle) => homePage.indexOf(needle));
  for (const index of order) assert.ok(index >= 0, "home section is missing");
  assert.deepEqual(order, [...order].sort((a, b) => a - b), "home sections are out of order");
  assert.ok(
    !existsSync(path.join(websiteDir, "src/components/home/whats-new-section.tsx")),
    "whats-new section should be removed",
  );

  const content = readFileSync(path.join(websiteDir, "src/lib/content.ts"), "utf8");
  assert.ok(!content.includes("whatsNew"), "whatsNew copy should be removed");
  assert.ok(!content.includes("还多了三件事"), "extra section copy should be removed");

  const performance = readFileSync(
    path.join(websiteDir, "src/components/home/performance-section.tsx"),
    "utf8",
  );
  assert.ok(!performance.includes("ripple"), "performance decoration should be removed");
  const css = readFileSync(path.join(websiteDir, "src/app/globals.css"), "utf8");
  assert.ok(!/performance-ripple|ripple-ring|ripple-out/.test(css), "ripple CSS should be removed");
});

test("hero and feature stories render real recordings with motion controls", () => {
  const hero = readFileSync(
    path.join(websiteDir, "src/components/home/hero-section.tsx"),
    "utf8",
  );
  const stories = readFileSync(
    path.join(websiteDir, "src/components/home/feature-stories.tsx"),
    "utf8",
  );
  const content = readFileSync(path.join(websiteDir, "src/lib/content.ts"), "utf8");
  const video = readFileSync(
    path.join(websiteDir, "src/components/site/product-video.tsx"),
    "utf8",
  );
  const css = readFileSync(path.join(websiteDir, "src/app/globals.css"), "utf8");

  assert.ok(hero.includes("ProductVideo") && hero.includes('videoAsset(lang, "hero")'));
  assert.ok(stories.includes("ProductVideo") && stories.includes("videoAsset(lang, story.video)"));
  for (const key of ['video: "devices"', 'video: "preview"', 'video: "search"']) {
    assert.ok(content.includes(key), `missing feature video ${key}`);
  }
  assert.ok(video.includes("IntersectionObserver"), "videos must observe viewport visibility");
  assert.ok(video.includes("prefers-reduced-motion: reduce"), "videos must honor reduced motion");
  assert.ok(video.includes("togglePlayback"), "videos must support manual playback toggle");
  assert.ok(video.includes("<video"), "recording element must be a real video");
  assert.match(css, /@media \(prefers-reduced-motion: reduce\)[\s\S]*animation: none/);
  assert.match(css, /@media \(prefers-reduced-motion: reduce\)[\s\S]*\.product-video-el/);
});

test("home, MCP, and 404 share the SiteShell navigation and footer", () => {
  for (const relative of [
    "src/components/home/home-page.tsx",
    "src/components/mcp/mcp-page.tsx",
    "src/app/not-found.tsx",
  ]) {
    const source = readFileSync(path.join(websiteDir, relative), "utf8");
    assert.ok(source.includes("SiteShell"), `${relative} must use SiteShell`);
  }

  const notFound = readFileSync(path.join(websiteDir, "src/app/not-found.tsx"), "utf8");
  assert.ok(notFound.includes('assetPath("/")'), "404 must link to Chinese home");
  assert.ok(notFound.includes('assetPath("/en/")'), "404 must link to English home");

  const postbuild = readFileSync(
    path.join(websiteDir, "scripts/fix-locale-html.mjs"),
    "utf8",
  );
  assert.ok(postbuild.includes('"404.html"'), "postbuild must handle 404.html");
  assert.ok(postbuild.includes('"404/index.html"'), "postbuild must handle 404/index.html");
  assert.ok(postbuild.includes("404 — 页面不存在 · Sonar"), "404 title must be set");
});

test("navigation and download panel keep working without JavaScript", () => {
  const navbar = readFileSync(path.join(websiteDir, "src/components/site/navbar.tsx"), "utf8");
  assert.ok(navbar.includes('href="#mobile-menu"'), "mobile menu trigger must be a fragment link");
  assert.ok(navbar.includes('id="mobile-menu"'), "mobile menu must always be in the HTML");
  assert.ok(!navbar.includes("{open ?"), "mobile menu must not depend on React state to render");

  const download = readFileSync(
    path.join(websiteDir, "src/components/site/download-panel.tsx"),
    "utf8",
  );
  assert.ok(download.includes("download-all-links"), "download panel needs no-JS link fallback");
  assert.ok(download.includes("OS_ORDER.map((item)"), "all platform panels must be rendered");
  assert.ok(download.includes("copy.install.notes[item]"), "each platform needs install notes");

  const css = readFileSync(path.join(websiteDir, "src/app/globals.css"), "utf8");
  assert.match(css, /\.mobile-menu:target\s*\{[^}]*display:\s*flex/);
  assert.match(css, /\.no-js \.download-tabs\s*\{[^}]*display:\s*none/);
  assert.match(css, /\.no-js \.download-all-links\s*\{[^}]*display:\s*flex/);
});
