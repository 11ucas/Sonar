import { build } from 'esbuild';
import { copyFile, mkdir, rm } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = dirname(fileURLToPath(import.meta.url));
const outDir = resolve(root, '../vendor/wysiwyg');
await mkdir(outDir, { recursive: true });

const common = {
  bundle: true,
  minify: true,
  format: 'iife',
  target: 'es2020',
  legalComments: 'none',
  logLevel: 'info',
  absWorkingDir: root,
};

await build({
  ...common,
  entryPoints: ['src/md-entry.ts'],
  outfile: resolve(outDir, 'sonar-md.js'),
  globalName: 'SonarMarkdown',
});

await build({
  ...common,
  entryPoints: ['src/editor-entry.ts'],
  outfile: resolve(outDir, 'sonar-wysiwyg.js'),
  globalName: 'SonarWysiwyg',
});

const mermaidOutDir = resolve(outDir, 'mermaid');
await rm(mermaidOutDir, { recursive: true, force: true });
await build({
  ...common,
  entryPoints: ['src/mermaid-entry.ts'],
  outdir: mermaidOutDir,
  splitting: true,
  format: 'esm',
  entryNames: 'sonar-mermaid',
  chunkNames: 'chunks/[name]-[hash]',
});
await copyFile(resolve(root, 'node_modules/mermaid/LICENSE'), resolve(mermaidOutDir, 'LICENSE'));

await build({
  ...common,
  entryPoints: ['src/editor.css'],
  outfile: resolve(outDir, 'sonar-wysiwyg.css'),
});
