import assert from "node:assert/strict";
import {
  existsSync,
  readFileSync,
  readdirSync,
  statSync,
} from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const websiteDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const repoDir = path.resolve(websiteDir, "..");

function readRepo(relativePath) {
  return readFileSync(path.join(repoDir, relativePath), "utf8");
}

function readWebsite(relativePath) {
  return readFileSync(path.join(websiteDir, relativePath), "utf8");
}

function walkFiles(dir, extensions) {
  const files = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      files.push(...walkFiles(full, extensions));
    } else if (!extensions || extensions.some((extension) => entry.name.endsWith(extension))) {
      files.push(full);
    }
  }
  return files;
}

function markdownHeadings(markdown) {
  return markdown
    .split("\n")
    .map((line) => line.match(/^(#{2,3})\s+/))
    .filter(Boolean)
    .map((match) => match[1].length);
}

function markdownRelativeLinks(markdown) {
  const links = new Set();
  for (const match of markdown.matchAll(/\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g)) {
    const target = match[1];
    if (
      target.startsWith("http://") ||
      target.startsWith("https://") ||
      target.startsWith("#") ||
      target.startsWith("mailto:")
    ) {
      continue;
    }
    const file = target.split("#")[0];
    if (!file || file === "README.md" || file === "README.zh-CN.md") continue;
    links.add(file.replace(/^docs\/readme\/(?:en|zh)\//, "docs/readme/<lang>/"));
  }
  return [...links].sort();
}

function htmlImageSources(markdown) {
  return [...markdown.matchAll(/<img[^>]+src="([^"]+)"/g)].map((match) => match[1]);
}

test("site defaults to the dark obsidian theme and keeps a light override", () => {
  const layout = readWebsite("src/app/layout.tsx");
  assert.match(layout, /className="dark"/);
  assert.match(layout, /data-theme="dark"/);
  assert.match(layout, /saved === 'light' \? 'light' : 'dark'/);

  const provider = readWebsite("src/components/site/site-provider.tsx");
  assert.match(provider, /useState<Theme>\("dark"\)/);
  assert.match(provider, /savedTheme === "light" \? "light" : "dark"/);

  const css = readWebsite("src/app/globals.css");
  assert.match(css, /:root\s*\{[\s\S]*--background: 0 0% 2%;[\s\S]*color-scheme: dark;/);
  assert.match(css, /\.light\s*\{[\s\S]*--background: 48 20% 97%;[\s\S]*color-scheme: light;/);
  assert.match(css, /\.hero-spotlight\s*\{/);
  assert.match(css, /\.mono-label\s*\{/);
});

test("landing page renders the seven minimalist v1 sections in order with all anchors", () => {
  const landing = readWebsite("src/components/site/landing.tsx");
  const expectedOrder = [
    "<Hero />",
    "<AccessSection />",
    "<MountSection />",
    "<McpSection />",
    "<PreviewEditSection />",
    "<WorkbenchSection />",
    "<InstallSection />",
  ];
  let previous = -1;
  for (const tag of expectedOrder) {
    const position = landing.indexOf(tag);
    assert.ok(position > previous, `${tag} must appear in the seven-section order`);
    previous = position;
  }

  const sectionAnchors = [
    ["access-section.tsx", "access"],
    ["mount-section.tsx", "mount"],
    ["mcp-section.tsx", "mcp"],
    ["preview-edit-section.tsx", "preview"],
    ["workbench-section.tsx", "workbench"],
    ["workbench-section.tsx", "native"],
    ["install-section.tsx", "install"],
  ];
  for (const [file, id] of sectionAnchors) {
    const source = readWebsite(`src/components/site/${file}`);
    assert.match(source, new RegExp(`id="${id}"`), `${file} must own #${id}`);
  }
});

test("website removes construction placeholder labels while preserving swappable media slots", () => {
  const forbiddenLabels =
    /ENGINEERING PLACEHOLDER|INTERACTIVE PLACEHOLDER|SWAP WITH SCREEN CAPTURE|LIVE PLACEHOLDER|SCHEMATIC \/ REPLACEABLE|工程风占位帧/;
  for (const file of walkFiles(path.join(websiteDir, "src"), [".ts", ".tsx"])) {
    assert.doesNotMatch(
      readFileSync(file, "utf8"),
      forbiddenLabels,
      `${path.relative(repoDir, file)} must not expose placeholder chrome`,
    );
  }

  const frame = readWebsite("src/components/site/engineering-frame.tsx");
  assert.match(frame, /data-media-slot=\{slot\}/);
});

test("hero, install and interactive canvases contain the required v1 surfaces", () => {
  const home = readWebsite("src/lib/home.ts");
  assert.match(
    home,
    /curl -fsSL https:\/\/raw\.githubusercontent\.com\/11ucas\/Sonar\/main\/packaging\/macos\/install\.sh \| bash/,
  );
  assert.match(home, /~180 ms/);
  assert.match(home, /~137 MiB/);
  assert.match(home, /9\.6 ms/);
  assert.match(home, /47\.9 MiB/);
  assert.match(home, /stageTabs:/);
  assert.match(home, /markdownModes:/);
  assert.match(home, /auditEvents:/);
  assert.match(home, /cliItems:/);

  const install = readWebsite("src/components/site/install-section.tsx");
  assert.match(install, /getDownloadUrl\(release, "android", "arm64"\)/);
  assert.match(install, /androidCta/);
  assert.match(install, /iosNote/);

  const i18n = readWebsite("src/lib/i18n.ts");
  assert.match(i18n, /No public invite link is published here/);
  assert.match(i18n, /不提供公开邀请链接/);
  assert.doesNotMatch(i18n, /testflight\.apple\.com\/join/i);
});

test("MCP guide covers setup, lifecycle, five clients, tools, resources, anchors and policy", () => {
  const mcpCopy = readWebsite("src/lib/mcp.ts");
  assert.match(mcpCopy, /id: "claude-code"/);
  assert.match(mcpCopy, /id: "codex-cli"/);
  assert.match(mcpCopy, /id: "cursor"/);
  assert.match(mcpCopy, /id: "claude-desktop"/);
  assert.match(mcpCopy, /id: "generic"/);
  assert.match(mcpCopy, /--when-closed=launch/);
  assert.match(mcpCopy, /--when-closed=headless/);
  assert.match(mcpCopy, /--when-closed=error/);
  assert.match(mcpCopy, /--allow-headless-roots/);
  assert.match(mcpCopy, /SONAR_MCP_HEADLESS_ROOTS/);
  assert.match(mcpCopy, /denylist_exceptions/);

  for (const tool of [
    "sonar_list_hosts",
    "sonar_search",
    "sonar_list_dir",
    "sonar_stat",
    "sonar_read_file",
    "sonar_space_stage",
  ]) {
    assert.match(mcpCopy, new RegExp(tool));
  }
  for (const resource of [
    "sonar://hosts",
    "sonar://space",
    "sonar://host/{host_id}/{path}",
    "sonar://wechat/{filter}",
  ]) {
    assert.match(mcpCopy, new RegExp(resource.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")));
  }

  const page = readWebsite("src/app/mcp/page.tsx");
  assert.match(page, /mcpCopyByLang/);
  assert.match(page, /CommandBar/);
  assert.match(page, /EngineeringFrame/);
  assert.match(page, /aria-label="MCP sections"/);
});

test("feature manual uses sticky left TOC and v1 stage filter", () => {
  const page = readWebsite("src/components/site/features-page.tsx");
  assert.match(page, /lg:sticky/);
  assert.match(page, /tocLabel/);
  assert.match(page, /IntersectionObserver/);
  assert.match(page, /featureGroupsByLang/);
  assert.match(page, /filterV1/);

  const features = readWebsite("src/lib/features.ts");
  assert.match(features, /stage: "new"/);
  assert.match(features, /stage: "rebuilt"/);
  assert.match(features, /stage: "core"/);
  assert.match(features, /Liquid Glass/);
  assert.match(features, /Apache-2\.0/);
});

test("native preview copy preserves accurate Markdown, image editing and WebView facts", () => {
  const home = readWebsite("src/lib/home.ts");
  const features = readWebsite("src/lib/features.ts");
  const readmes = `${readRepo("README.md")}\n${readRepo("README.zh-CN.md")}`;

  for (const source of [home, features]) {
    assert.match(source, /MDX/);
    assert.match(source, /256 KB/);
    assert.match(source, /TeX/);
    assert.match(source, /Mermaid/);
    assert.match(source, /PDFium/);
    assert.match(source, /EXIF \/ ICC/);
    assert.match(source, /WebView2/);
    assert.match(source, /WebKitGTK 4\.1/);
    assert.doesNotMatch(source, /调色/);
  }

  assert.match(readmes, /MDX/);
  assert.match(readmes, /256 KB/);
  assert.match(readmes, /TeX/);
  assert.match(readmes, /Mermaid/);
  assert.match(readmes, /denylist_exceptions/);
  assert.match(readmes, /sonar mcp --when-closed=launch/);
  assert.match(readmes, /sonar mcp --when-closed=headless/);
  assert.doesNotMatch(readmes, /调色/);
});

test("old v0.4 website media and sync pipeline are removed", () => {
  assert.equal(existsSync(path.join(websiteDir, "scripts/sync-assets.mjs")), false);
  assert.equal(existsSync(path.join(websiteDir, "public/shots")), false);
  assert.equal(existsSync(path.join(websiteDir, "public/demos")), false);
  assert.equal(existsSync(path.join(repoDir, "packaging/r2-publish.sh")), false);
  assert.equal(existsSync(path.join(repoDir, "packaging/r2-publish_test.sh")), false);

  const packageJson = readWebsite("package.json");
  assert.doesNotMatch(packageJson, /sync-assets|"assets"\s*:/);

  const pagesWorkflow = readRepo(".github/workflows/pages.yml");
  assert.doesNotMatch(pagesWorkflow, /NEXT_PUBLIC_STATIC_BASE|publish-media|r2-publish\.sh|docs\/readme/);

  const ciWorkflow = readRepo(".github/workflows/ci.yml");
  assert.doesNotMatch(ciWorkflow, /NEXT_PUBLIC_STATIC_BASE/);
  assert.doesNotMatch(ciWorkflow, /r2-publish_test\.sh/);

  const stalePattern =
    /RealShot|RealAppDemo|ui-mock|demo-shots|sync-assets|public\/shots|public\/demos|capability-art|connect-section|device-hub-section|split-section|more-capabilities|lightbox|native-section|ecosystem-strip/;
  for (const file of walkFiles(path.join(websiteDir, "src"), [".ts", ".tsx"])) {
    assert.doesNotMatch(readFileSync(file, "utf8"), stalePattern, path.relative(repoDir, file));
  }
});

test("README media only keeps the referenced v1 screenshots", () => {
  const expected = [
    "v1-connect.jpg",
    "v1-hero.jpg",
    "v1-history.jpg",
    "v1-mcp.jpg",
    "v1-mount.jpg",
    "v1-preview.jpg",
    "v1-quickjump.jpg",
  ];
  for (const language of ["en", "zh"]) {
    const dir = path.join(repoDir, "docs/readme", language);
    const files = readdirSync(dir).filter((name) => statSync(path.join(dir, name)).isFile()).sort();
    assert.deepEqual(files, expected, `docs/readme/${language} must only contain referenced v1 media`);
  }
  assert.equal(
    readdirSync(path.join(repoDir, "docs/readme")).filter((name) =>
      statSync(path.join(repoDir, "docs/readme", name)).isDirectory(),
    ).length,
    2,
  );

  const english = readRepo("README.md");
  const chinese = readRepo("README.zh-CN.md");
  for (const source of [english, chinese]) {
    const images = htmlImageSources(source);
    assert.equal(images.length, 8, "expected the logo plus seven v1 screenshots");
    for (const image of images) {
      assert.ok(existsSync(path.join(repoDir, image)), `missing README image: ${image}`);
    }
  }
  const englishShots = htmlImageSources(english).filter((image) => image.startsWith("docs/readme/"));
  const chineseShots = htmlImageSources(chinese).filter((image) => image.startsWith("docs/readme/"));
  assert.equal(englishShots.length, 7);
  assert.equal(chineseShots.length, 7);
  assert.ok(englishShots.every((image) => image.startsWith("docs/readme/en/v1-")));
  assert.ok(chineseShots.every((image) => image.startsWith("docs/readme/zh/v1-")));
});

test("English and Chinese READMEs stay structurally mirrored", () => {
  const english = readRepo("README.md");
  const chinese = readRepo("README.zh-CN.md");
  assert.deepEqual(markdownHeadings(english), markdownHeadings(chinese));
  assert.deepEqual(markdownRelativeLinks(english), markdownRelativeLinks(chinese));

  const englishTables = (english.match(/^\| ---/gm) ?? []).length;
  const chineseTables = (chinese.match(/^\| ---/gm) ?? []).length;
  assert.equal(englishTables, chineseTables);

  const englishCodeBlocks = (english.match(/^```/gm) ?? []).length;
  const chineseCodeBlocks = (chinese.match(/^```/gm) ?? []).length;
  assert.equal(englishCodeBlocks, chineseCodeBlocks);

  assert.match(english, /## Existing capabilities × 1\.0 additions/);
  assert.match(chinese, /## 既有能力 × 1\.0 新增/);

  for (const source of [english, chinese]) {
    for (const relativeLink of markdownRelativeLinks(source)) {
      if (relativeLink.includes("<lang>")) continue;
      assert.ok(
        existsSync(path.join(repoDir, relativeLink)),
        `README relative link does not exist: ${relativeLink}`,
      );
    }
    for (const image of htmlImageSources(source)) {
      assert.ok(existsSync(path.join(repoDir, image)), `README image does not exist: ${image}`);
    }
  }
});
