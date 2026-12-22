import { beforeAll, describe, expect, it } from 'vitest';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import * as md from '../markdown';
import { isWysiwygStable } from '../editor';

beforeAll(() => {
  (globalThis as { SonarMarkdown?: unknown }).SonarMarkdown = { ...md };
});

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../../../..');

function corpus(): { name: string; content: string }[] {
  const files: string[] = [];
  const docsDir = join(repoRoot, 'docs');
  if (existsSync(docsDir)) {
    for (const name of readdirSync(docsDir)) {
      if (name.endsWith('.md')) files.push(join('docs', name));
    }
  }
  for (const name of ['README.md', 'README.zh-CN.md', 'AGENTS.md', 'CHANGELOG.md']) {
    if (existsSync(join(repoRoot, name))) files.push(name);
  }
  return files.map(name => ({ name, content: readFileSync(join(repoRoot, name), 'utf8') }));
}

describe('仓库文档语料往返', () => {
  it('收录到仓库 Markdown 文档', () => {
    expect(corpus().length).toBeGreaterThanOrEqual(4);
  });

  for (const file of corpus()) {
    it(`往返稳定：${file.name}`, () => {
      expect(isWysiwygStable(file.content)).toBe(true);
    });
  }
});
