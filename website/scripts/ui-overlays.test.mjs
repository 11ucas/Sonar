import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const websiteDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

// #365: the install card for the current platform and the hero preview render a
// BorderBeam on top of clickable content. The beam is purely decorative, so it
// must stay click-through or it silently swallows every click underneath.
test("BorderBeam never captures pointer events", () => {
  const source = readFileSync(path.join(websiteDir, "src/components/ui/border-beam.tsx"), "utf8");
  const classNames = source.match(/className=\{cn\(([\s\S]*?)\n\s*\)\}/)?.[1] ?? "";
  assert.match(classNames, /(^|[\s"'])pointer-events-none([\s"']|$)/);
});

test("decorative overlays in MagicCard stay click-through", () => {
  const source = readFileSync(path.join(websiteDir, "src/components/ui/magic-card.tsx"), "utf8");
  assert.match(source, /pointer-events-none absolute -inset-px/);
});
