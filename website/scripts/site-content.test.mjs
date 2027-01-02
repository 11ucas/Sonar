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

function readSite(relativePath) {
  return readFileSync(path.join(websiteDir, relativePath), "utf8");
}

function walkFiles(dir, extensions) {
  const files = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === "node_modules" || entry.name === ".next" || entry.name === "out") {
      continue;
    }
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      files.push(...walkFiles(full, extensions));
    } else if (!extensions || extensions.some((extension) => entry.name.endsWith(extension))) {
      files.push(full);
    }
  }
  return files;
}

function claim(source, regex, message) {
  assert.ok(regex.test(source), message);
}

function count(source, regex) {
  return [...source.matchAll(regex)].length;
}

function markdownHeadings(markdown) {
  return markdown
    .split("\n")
    .map((line) => line.match(/^(#{2,4})\s+/))
    .filter(Boolean)
    .map((match) => match[1].length);
}

function markdownImages(markdown) {
  return [...markdown.matchAll(/<img[^>]+src="([^"]+)"/g)].map((match) => match[1]);
}

function normalizedMarkdownLinks(markdown) {
  return [
    ...new Set(
      [...markdown.matchAll(/\]\(([^)\s]+)(?:\s+"[^"]*")?\)/g)]
        .map((match) => match[1])
        .filter((target) => !/^(?:https?:|#|mailto:)/.test(target))
        .map((target) => target.split("#")[0])
        .filter((target) => target && target !== "README.md" && target !== "README.zh-CN.md")
        .map((target) => (/^CHANGELOG(?:\.en)?\.md$/.test(target) ? "CHANGELOG.md" : target)),
    ),
  ].sort();
}

test("site defaults to obsidian dark while preserving the light theme and bilingual controls", () => {
  const layout = readSite("src/app/layout.tsx");
  claim(layout, /className="dark"/, "root layout must default to dark");
  claim(layout, /data-theme="dark"/, "root layout must expose the dark data theme");
  claim(layout, /saved === ['"]light['"] \? ['"]light['"] : ['"]dark['"]/, "theme bootstrap must keep light opt-in");

  const provider = readSite("src/components/site/site-provider.tsx");
  claim(provider, /useState<Theme>\(["']dark["']\)/, "provider must default to dark");
  claim(provider, /sonar-site-lang/, "language preference must persist");
  claim(provider, /sonar-site-theme/, "theme preference must persist");
  claim(provider, /toggleLang/, "provider must expose language switching");
  claim(provider, /toggleTheme/, "provider must expose theme switching");
  claim(provider, /document\.documentElement\.lang/, "language switch must update the document language");

  const css = readSite("src/app/globals.css");
  claim(css, /:root\s*\{[\s\S]*--background:\s*0 0% 3%;[\s\S]*color-scheme:\s*dark;/, "default palette must be dark obsidian");
  claim(css, /\.light\s*\{[\s\S]*color-scheme:\s*light;/, "light theme override must remain available");
  assert.doesNotMatch(css, /frame-grid|frame-scan|blueprint-grid|scanline/i);
});

test("homepage renders seven focused sections in order with every anchor", () => {
  const landing = readSite("src/components/site/landing.tsx");
  const order = [
    "<Hero />",
    "<AccessSection />",
    "<MountSection />",
    "<McpSection />",
    "<PreviewEditSection />",
    "<WorkbenchSection />",
    "<InstallSection />",
  ];
  let previous = -1;
  for (const tag of order) {
    const position = landing.indexOf(tag);
    assert.ok(position > previous, `${tag} must appear in the seven-section order`);
    previous = position;
  }

  const anchors = [
    ["access-section.tsx", "access"],
    ["mount-section.tsx", "mount"],
    ["mcp-section.tsx", "mcp"],
    ["preview-edit-section.tsx", "preview"],
    ["workbench-section.tsx", "workbench"],
    ["workbench-section.tsx", "native"],
    ["install-section.tsx", "install"],
  ];
  for (const [file, id] of anchors) {
    claim(readSite(`src/components/site/${file}`), new RegExp(`id="${id}"`), `${file} must own #${id}`);
  }

  const hero = readSite("src/components/site/hero.tsx");
  claim(hero, /text-center/, "hero must be centered");
  claim(hero, /HeroStage/, "hero must include the wide interactive stage");
  claim(hero, /t\.hero\.installTabs/, "hero must include the one-line install bar");
  claim(hero, /copy\.telemetry/, "hero must include the measured baseline");
  claim(hero, /copy\.protocols/, "hero must include the protocol strip");
  claim(hero, /primaryCta/, "hero must expose the primary download CTA");
  claim(hero, /secondaryCta/, "hero must expose the secondary CTA");
});

test("interactive demos are real stateful components and preserve swappable media slots", () => {
  const statefulComponents = [
    ["hero-stage.tsx", /useState/],
    ["access-section.tsx", /useState/],
    ["mount-section.tsx", /useState/],
    ["mcp-section.tsx", /useState/],
    ["preview-edit-section.tsx", /useState/],
    ["install-section.tsx", /setSelectedRelease/],
  ];
  for (const [file, pattern] of statefulComponents) {
    const source = readSite(`src/components/site/${file}`);
    claim(source, pattern, `${file} must implement real interactive state`);
  }

  const access = readSite("src/components/site/access-section.tsx");
  claim(access, /aria-pressed/, "access topology nodes must expose their selected state");
  const mount = readSite("src/components/site/mount-section.tsx");
  claim(mount, /role="tab"/, "mount CLI must be tabbable");
  const mcp = readSite("src/components/site/mcp-section.tsx");
  claim(mcp, /event\.kind === filter/, "MCP audit stream must actually filter events");
  const preview = readSite("src/components/site/preview-edit-section.tsx");
  claim(preview, /FormatVisual/, "preview format capsules must switch real content");
  claim(preview, /markdownState === "preview"[\s\S]*markdownState === "wysiwyg"[\s\S]*markdownState === "source"/, "Markdown demo must render all three states");
  claim(preview, /data-media-slot="home-markdown-three-states"/, "Markdown demo must stay replaceable");
  assert.equal(count(preview, /copy\.webviewNote/g), 1, "preview WebView note must render once");

  const engineeringFrame = readSite("src/components/site/engineering-frame.tsx");
  claim(engineeringFrame, /data-media-slot=\{slot\}/, "MediaStage must keep the data-media-slot hook");
  const slotIds = [
    "home-hero-stage",
    "home-access-topology",
    "home-mount-terminal",
    "home-mcp-flow",
    "home-mcp-audit",
    "home-mcp-quickstart",
    "home-preview-stage",
    "home-markdown-three-states",
    "home-native-benchmarks",
  ];
  const siteSource = walkFiles(path.join(websiteDir, "src"), [".tsx"])
    .map((file) => readFileSync(file, "utf8"))
    .join("\n");
  for (const slot of slotIds) {
    assert.ok(siteSource.includes(`"${slot}"`), `missing media slot ${slot}`);
  }
});

test("no construction placeholders, blueprint chrome, or legacy visual clutter remains", () => {
  const forbidden =
    /PLACEHOLDER|SWAP WITH|blueprint[-_ ]?grid|frame[-_ ]?grid|frame[-_ ]?scan|CrossTick|sg-grid|bg-grid|scan[-_ ]?line|placeholder\s*[:=]/i;
  for (const file of walkFiles(path.join(websiteDir, "src"), [".ts", ".tsx"])) {
    assert.doesNotMatch(
      readFileSync(file, "utf8"),
      forbidden,
      `${path.relative(repoDir, file)} must not contain construction chrome`,
    );
  }
});

test("home copy and data cover all seven screens and 1.0 technical boundaries", () => {
  const home = readSite("src/lib/home.ts");
  const i18n = readSite("src/lib/i18n.ts");
  const [zhPart, enPart = ""] = home.split("const en: HomeCopy");
  assert.ok(enPart.length > 0, "English home copy must exist");
  claim(
    i18n,
    /curl -fsSL https:\/\/raw\.githubusercontent\.com\/11ucas\/Sonar\/main\/packaging\/macos\/install\.sh \| bash/,
    "hero one-line install must use the macOS installer",
  );

  for (const [name, part] of [
    ["Chinese", zhPart],
    ["English", enPart],
  ]) {
    for (const token of [
      'id: "workspace"',
      'id: "preview"',
      'id: "gateway"',
      'id: "mount"',
      "~180 ms",
      "~137 MiB",
      "47.9 MiB",
      "9.6 / 11.4 ms",
      "FSKit",
      "WinFsp",
      "fuse3",
      "ENOTSUP",
      "1 GiB",
      "sonar mount doctor",
      "--when-closed=launch",
      "denylist_exceptions",
      "ALLOW",
      "DENY",
      "MDX",
      "256 KB",
      "TeX",
      "Mermaid",
      "PDFium",
      "EXIF / ICC",
      "WebView2",
      "WebKitGTK 4.1",
      "4 MiB",
    ]) {
      assert.ok(part.includes(token), `${name} home copy must include ${token}`);
    }
    for (const node of ['id: "remote"', 'id: "storage"', 'id: "connect"']) {
      assert.ok(part.includes(node), `${name} access copy must include ${node}`);
    }
    for (const command of ['id: "mount"', 'id: "list"', 'id: "unmount"', 'id: "doctor"']) {
      assert.ok(part.includes(command), `${name} Mount CLI must include ${command}`);
    }
  }

  assert.equal(count(home, /stageTabs:\s*\[/g), 2);
  assert.equal(count(home, /auditFilters:\s*\[/g), 2);
  assert.equal(count(home, /platforms:\s*\[/g), 2);
  assert.equal(count(home, /formats:\s*\[/g), 2);
  assert.doesNotMatch(home, /调色/);
});

test("MCP page adds anchor navigation and complete client, tool, resource, and policy coverage", () => {
  const page = readSite("src/app/mcp/page.tsx");
  claim(page, /sticky top-\[57px\]/, "MCP manual must have a sticky on-page anchor bar");
  claim(page, /copy\.anchors\.map/, "anchor bar must render every section anchor");
  claim(page, /IntersectionObserver/, "anchor bar must track the active section");
  claim(page, /aria-label=\{lang === "zh" \? "页内快捷导航" : "On-page navigation"\}/, "anchor bar needs an accessible label");
  claim(page, /id=\{copy\.setup\.id\}/, "setup section must be anchorable");
  claim(page, /id=\{copy\.security\.id\}/, "security section must be anchorable");
  claim(page, /CommandBar/, "MCP page must show the quick-start command");

  const copy = readSite("src/lib/mcp.ts");
  const [zhPart, enPart = ""] = copy.split("const en: McpPageCopy");
  assert.ok(enPart.length > 0, "English MCP manual must exist");
  for (const [name, part] of [
    ["Chinese", zhPart],
    ["English", enPart],
  ]) {
    for (const anchor of ['id: "setup"', 'id: "lifecycle"', 'id: "clients"', 'id: "tools"', 'id: "resources"', 'id: "security"']) {
      assert.ok(part.includes(anchor), `${name} MCP anchors must include ${anchor}`);
    }
    for (const client of ['id: "claude-code"', 'id: "codex-cli"', 'id: "cursor"', 'id: "claude-desktop"', 'id: "generic"']) {
      assert.ok(part.includes(client), `${name} MCP clients must include ${client}`);
    }
    for (const mode of ['value: "launch"', 'value: "headless"', 'value: "error"']) {
      assert.ok(part.includes(mode), `${name} lifecycle must include ${mode}`);
    }
    for (const tool of [
      "sonar_list_hosts",
      "sonar_search",
      "sonar_list_dir",
      "sonar_stat",
      "sonar_read_file",
      "sonar_space_stage",
    ]) {
      assert.ok(part.includes(tool), `${name} tools must include ${tool}`);
    }
    for (const resource of [
      "sonar://hosts",
      "sonar://space",
      "sonar://host/{host_id}/{path}",
      "sonar://wechat/{filter}",
    ]) {
      assert.ok(part.includes(resource), `${name} resources must include ${resource}`);
    }
    for (const token of [
      "--allow-headless-roots",
      "SONAR_MCP_HEADLESS_ROOTS",
      "denylist_exceptions",
      "127.0.0.1",
      "Bearer",
      "operation_logs",
      "untrusted_content",
      "CloudOnly",
      "0600",
    ]) {
      assert.ok(part.includes(token), `${name} MCP manual must include ${token}`);
    }
    const categories = part.match(/categories:\s*\[([\s\S]*?)\n\s*\],/);
    assert.ok(categories, `${name} MCP categories must exist`);
    assert.equal((categories[1].match(/^\s*"/gm) ?? []).length, 8, `${name} must list 8 sensitive-path categories`);
  }
});

test("feature manual adds 1.0 badges, v1 filter, sticky index, and rebuilt platform details", () => {
  const page = readSite("src/components/site/features-page.tsx");
  claim(page, /lg:sticky/, "features manual needs a sticky sidebar");
  claim(page, /IntersectionObserver/, "features manual index should track the active group");
  claim(page, /item\.badge !== "CORE"/, "v1 filter must keep 1.0 NEW and 1.0 REBUILT");
  claim(page, /featureGroupsByLang/, "features page must render bilingual feature groups");
  claim(page, /aria-pressed=\{selected\}/, "feature filter buttons must expose pressed state");
  claim(page, /<MonoTag tone=\{badgeTone\(item\.badge\)\}/, "each feature item must show its stage badge");

  const data = readSite("src/lib/features.ts");
  claim(data, /export type FeatureBadge = "1\.0 NEW" \| "1\.0 REBUILT" \| "CORE"/, "feature badge type must match the spec");
  claim(data, /仅看 1\.0 新增与重建/, "Chinese filter label must be present");
  claim(data, /1\.0 new & rebuilt only/, "English filter label must be present");

  const badges = data.match(/badge:\s*"([^"]+)"/g) ?? [];
  assert.ok(badges.length > 0);
  for (const badge of badges) {
    assert.match(badge, /badge:\s*"(?:1\.0 NEW|1\.0 REBUILT|CORE)"/);
  }

  const [zhPart, enPart = ""] = data.split("  en: [");
  assert.ok(enPart.length > 0, "English feature groups must exist");
  for (const marker of ['badge: "1.0 NEW"', 'badge: "1.0 REBUILT"', 'badge: "CORE"']) {
    assert.equal(
      count(zhPart, new RegExp(marker.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "g")),
      count(enPart, new RegExp(marker.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "g")),
      `zh/en must have matching counts for ${marker}`,
    );
  }
  for (const token of [
    "Liquid Glass",
    "Linux / Daemon",
    "路径索引回退",
    "path-index fallback",
    "更新下载断点续传",
    "Resumable update downloads",
    "Apache-2.0",
    "denylist_exceptions",
    "WebView2",
    "WebKitGTK 4.1",
    "EXIF / ICC",
    "256 KB",
    "MDX",
    "TeX",
    "Mermaid",
    "PDFium",
  ]) {
    assert.ok(data.includes(token), `feature manual must include ${token}`);
  }
  assert.doesNotMatch(data, /调色/);
});

test("install section supports dual channels, desktop auto-detection, Android APK, and read-only iOS", () => {
  const install = readSite("src/components/site/install-section.tsx");
  claim(install, /selectedRelease/, "install cards must honor the selected release channel");
  claim(install, /setSelectedRelease/, "channel toggle must switch releases");
  claim(install, /\["stable", "latest"\]/, "both stable and latest channels must be shown");
  claim(install, /orderedPlatforms/, "current desktop platform must be ranked first");
  claim(install, /getDownloadUrl\(release, "android", "arm64"\)/, "Android APK must be linked");
  claim(install, /iosNote/, "iOS must be documented as a read-only TestFlight endpoint");
  claim(install, /PlatformIcon/, "desktop platforms must render platform icons");

  const i18n = readSite("src/lib/i18n.ts");
  claim(i18n, /不提供公开邀请链接/, "Chinese iOS copy must say no public invite link is published");
  claim(i18n, /No public invite link/, "English iOS copy must say no public invite link is published");
  claim(i18n, /只读共享端/, "Chinese requirements must describe read-only endpoints");
  claim(i18n, /read-only endpoint/, "English requirements must describe read-only endpoints");
  assert.doesNotMatch(i18n, /testflight\.apple\.com\/join/);
});

test("v0.4 website media, components, and asset sync pipeline are removed", () => {
  const removedPaths = [
    "website/scripts/sync-assets.mjs",
    "website/public/shots",
    "website/public/demos",
    "website/src/components/site/connect-section.tsx",
    "website/src/components/site/device-hub-section.tsx",
    "website/src/components/site/split-section.tsx",
    "website/src/components/site/more-capabilities.tsx",
    "website/src/components/site/native-section.tsx",
    "website/src/components/site/real-app-demo.tsx",
    "website/src/components/site/ui-mock.tsx",
    "website/src/components/site/lightbox.tsx",
    "website/src/components/site/media.tsx",
    "website/src/components/site/capability-art.tsx",
    "website/src/lib/capabilities.ts",
    "website/src/lib/demo-shots.ts",
    "packaging/r2-publish.sh",
    "packaging/r2-publish_test.sh",
  ];
  for (const relativePath of removedPaths) {
    assert.equal(existsSync(path.join(repoDir, relativePath)), false, `${relativePath} should be removed`);
  }

  const packageJson = JSON.parse(readSite("package.json"));
  assert.equal(packageJson.scripts.assets, undefined);
  assert.doesNotMatch(JSON.stringify(packageJson), /sync-assets/);
  assert.match(packageJson.scripts.releases, /sync-releases\.mjs/);
  assert.match(packageJson.scripts.build, /npm run releases/);

  assert.doesNotMatch(readSite("next.config.mjs"), /NEXT_PUBLIC_STATIC_BASE/);

  const pagesWorkflow = readRepo(".github/workflows/pages.yml");
  assert.doesNotMatch(
    pagesWorkflow,
    /NEXT_PUBLIC_STATIC_BASE|publish-media|r2-publish\.sh|docs\/readme|docs\/screenshots|packaging\/icon\.svg/,
  );

  const ciWorkflow = readRepo(".github/workflows/ci.yml");
  assert.doesNotMatch(ciWorkflow, /NEXT_PUBLIC_STATIC_BASE|r2-publish_test\.sh/);

  assert.doesNotMatch(readRepo("packaging/ci-areas.sh"), /docs\/readme\/\*/);
  assert.doesNotMatch(readSite(".gitignore"), /public\/media\//);

  const staleSource =
    /RealShot|RealAppDemo|demoShots|MEDIA_MANIFEST|ui-mock|connect-section|device-hub-section|split-section|more-capabilities|native-section|capability-art|lightbox|capabilities\.ts|demo-shots/;
  for (const file of walkFiles(path.join(websiteDir, "src"), [".ts", ".tsx"])) {
    assert.doesNotMatch(readFileSync(file, "utf8"), staleSource, `${path.relative(repoDir, file)} still references removed v0.4 code`);
  }
});

test("README media only keeps the seven referenced v1.0 screenshots", () => {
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
    assert.deepEqual(files, expected, `docs/readme/${language} must contain exactly the seven v1.0 images`);
  }
  const languages = readdirSync(path.join(repoDir, "docs/readme")).filter((name) =>
    statSync(path.join(repoDir, "docs/readme", name)).isDirectory(),
  );
  assert.deepEqual(languages.sort(), ["en", "zh"]);

  const english = readRepo("README.md");
  const chinese = readRepo("README.zh-CN.md");
  assert.equal(markdownImages(english).length, 8, "English README must have the logo plus seven screenshots");
  assert.equal(markdownImages(chinese).length, 8, "Chinese README must have the logo plus seven screenshots");
  assert.equal(markdownImages(english).filter((src) => src.startsWith("docs/readme/")).length, 7);
  assert.equal(markdownImages(chinese).filter((src) => src.startsWith("docs/readme/")).length, 7);
  assert.ok(markdownImages(english).filter((src) => src.startsWith("docs/readme/")).every((src) => src.startsWith("docs/readme/en/v1-")));
  assert.ok(markdownImages(chinese).filter((src) => src.startsWith("docs/readme/")).every((src) => src.startsWith("docs/readme/zh/v1-")));
});

test("English and Chinese READMEs stay structurally mirrored and preserve v1.0 boundaries", () => {
  const english = readRepo("README.md");
  const chinese = readRepo("README.zh-CN.md");

  assert.deepEqual(markdownHeadings(english), markdownHeadings(chinese), "heading levels and count must mirror");
  assert.equal(count(english, /^\| ---/gm), count(chinese, /^\| ---/gm), "table count must mirror");
  assert.equal(count(english, /^```/gm), count(chinese, /^```/gm), "code block count must mirror");
  assert.deepEqual(
    normalizedMarkdownLinks(english),
    normalizedMarkdownLinks(chinese),
    "relative link targets must mirror",
  );

  for (const source of [english, chinese]) {
    assert.ok(source.split("\n").length < 260, "README should stay concise");
    assert.doesNotMatch(source, /PLACEHOLDER|SWAP WITH|调色|01-platforms|02-search|03-preview-poster|04-devices|05-git|06-space|07-tags|hero\.gif|hero\.mp4|hero-poster/);
    for (const image of markdownImages(source)) {
      assert.ok(existsSync(path.join(repoDir, image)), `README image must exist: ${image}`);
    }
    for (const link of normalizedMarkdownLinks(source)) {
      const file = link === "CHANGELOG.md" ? "CHANGELOG.md" : link;
      assert.ok(existsSync(path.join(repoDir, file)), `README relative link must exist: ${link}`);
    }
  }

  for (const token of [
    "MDX",
    "256 KB",
    "TeX",
    "Mermaid",
    "PDFium",
    "EXIF / ICC",
    "WebView2",
    "WebKitGTK 4.1",
    "denylist_exceptions",
    "--when-closed=headless",
    "--allow-headless-roots",
    "SONAR_MCP_HEADLESS_ROOTS",
    "1 GiB",
    "ENOTSUP",
    "If-Match",
    "If-None-Match",
    "WinFsp",
    "FSKit",
    "fuse3",
    "operation_logs",
    "untrusted_content",
    "CloudOnly",
    "Liquid Glass",
    "Linux / Daemon",
    "Range",
    "45",
    "Apache-2.0",
    "TestFlight",
    "NOTICE",
    "sonar://host/{host_id}/{path}",
    "sonar_space_stage",
    "4 MiB",
  ]) {
    assert.ok(english.includes(token), `English README must include ${token}`);
    assert.ok(chinese.includes(token), `Chinese README must include ${token}`);
  }
  assert.ok(english.includes("no public invite link"));
  assert.ok(chinese.includes("不提供公开邀请链接"));
});
