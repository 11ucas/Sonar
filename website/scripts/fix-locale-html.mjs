import { existsSync, readFileSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const websiteDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const outDir = path.join(websiteDir, "out");
const NOT_FOUND_TITLE = "404 — 页面不存在 · Sonar";

function setTitle(html, title) {
  if (/<title>[^<]*<\/title>/.test(html)) {
    return html.replace(/<title>[^<]*<\/title>/, `<title>${title}</title>`);
  }
  return html.replace("</head>", `<title>${title}</title></head>`);
}

// The shared root layout emits lang="zh-CN" for every static export. Rewrite
// the English routes so crawlers and assistive tech get the right language
// before the client boot script runs.
for (const relative of ["en/index.html", "en/mcp/index.html"]) {
  const file = path.join(outDir, relative);
  if (!existsSync(file)) {
    console.warn(`[locale-html] missing ${relative}`);
    continue;
  }
  const html = readFileSync(file, "utf8");
  const next = html.replace(/<html lang="zh-CN"/, '<html lang="en"');
  if (next === html) {
    console.warn(`[locale-html] no zh-CN html tag in ${relative}`);
    continue;
  }
  writeFileSync(file, next);
}

for (const relative of ["404.html", "404/index.html"]) {
  const file = path.join(outDir, relative);
  if (!existsSync(file)) {
    console.warn(`[locale-html] missing ${relative}`);
    continue;
  }
  const html = readFileSync(file, "utf8");
  const next = setTitle(html, NOT_FOUND_TITLE);
  if (next === html) {
    console.warn(`[locale-html] could not set title in ${relative}`);
    continue;
  }
  writeFileSync(file, next);
}
console.log("[locale-html] set lang=en on English routes and title on 404");
