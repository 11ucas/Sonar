import assert from "node:assert/strict";
import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const websiteDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const repoRoot = path.resolve(websiteDir, "..");

const V1_ASSETS = [
  "v1-hero.jpg",
  "v1-connect.jpg",
  "v1-preview.jpg",
  "v1-quickjump.jpg",
  "v1-history.jpg",
  "v1-mcp.jpg",
  "v1-mount.jpg",
];

test("localized home, MCP and 404 routes exist", () => {
  for (const relative of [
    "src/app/(zh)/page.tsx",
    "src/app/(zh)/mcp/page.tsx",
    "src/app/(en)/en/page.tsx",
    "src/app/(en)/en/mcp/page.tsx",
    "src/app/not-found.tsx",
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

test("every landing capture exists for both languages", () => {
  const script = readFileSync(path.join(websiteDir, "scripts/sync-assets.mjs"), "utf8");
  for (const file of V1_ASSETS) {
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
