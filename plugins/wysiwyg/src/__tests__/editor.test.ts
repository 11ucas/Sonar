import { beforeAll, describe, expect, it } from 'vitest';
import * as md from '../markdown';
import { createWysiwyg, isWysiwygStable, wysiwygFallbackReason, type WysiwygInstance } from '../editor';

beforeAll(() => {
  (globalThis as { SonarMarkdown?: unknown }).SonarMarkdown = { ...md };
});

function mount(markdown: string, resolveImageSrc?: (src: string) => string): { host: HTMLElement; wy: WysiwygInstance } {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const wy = createWysiwyg({ element: host, resolveImageSrc });
  wy.setMarkdown(markdown);
  return { host, wy };
}

describe('所见即所得编辑器', () => {
  it('载入后未编辑不改变 Markdown，也不标记为有修改', () => {
    const source = '# 标题\n\n正文 **粗体** 与 *斜体*，以及 `code`。\n';
    const { wy } = mount(source);
    try {
      expect(wy.hasChanges()).toBe(false);
      expect(wy.getMarkdown()).toBe(source);
      expect(wy.getHeadings()).toMatchObject([{ level: 1, text: '标题' }]);
    } finally {
      wy.destroy();
    }
  });

  it('编辑后返回稳定 Markdown 并标记为有修改，markClean 后恢复干净', () => {
    const { wy } = mount('标题\n\n正文\n');
    try {
      wy.editor.commands.setTextSelection(1);
      wy.editor.commands.insertContent('前缀');
      expect(wy.hasChanges()).toBe(true);
      const saved = wy.getMarkdown();
      expect(saved).toContain('前缀标题');
      wy.markClean();
      expect(wy.hasChanges()).toBe(false);
      expect(wy.getMarkdown()).toBe(saved);
    } finally {
      wy.destroy();
    }
  });

  it('任务列表、表格、代码块、引用、Callout、公式与原始 HTML 都能载入并写回', () => {
    const source = [
      '- [x] 完成',
      '- [ ] 未完成',
      '',
      '| 甲 | 乙 |',
      '| --- | --- |',
      '| 1 | 2 |',
      '',
      '```js',
      'const a = 1;',
      '```',
      '',
      '> [!TIP]',
      '> 提示内容',
      '',
      '行内 $x^2$ 公式',
      '',
      '$$',
      'E = mc^2',
      '$$',
      '',
      '<details>',
      '<summary>详情</summary>',
      '正文',
      '</details>',
    ].join('\n');
    const { wy } = mount(source);
    try {
      const types = wy.editor.state.doc.content.content.map(n => n.type.name);
      expect(types).toEqual(expect.arrayContaining(['taskList', 'table', 'codeBlock', 'callout', 'mathBlock', 'rawHtmlBlock']));
      const saved = wy.getMarkdown();
      expect(saved).toContain('- [x] 完成');
      expect(saved).toContain('- [ ] 未完成');
      expect(saved).toContain('| 甲 | 乙 |');
      expect(saved).toContain('```js\nconst a = 1;\n```');
      expect(saved).toContain('> [!TIP]\n> 提示内容');
      expect(saved).toContain('$x^2$');
      expect(saved).toContain('$$\nE = mc^2\n$$');
      expect(saved).toContain('<details>\n<summary>详情</summary>\n正文\n</details>');
      expect(isWysiwygStable(source)).toBe(true);
    } finally {
      wy.destroy();
    }
  });

  it('图片地址通过宿主解析显示，但写回保留原始 Markdown 相对路径', () => {
    const { wy } = mount('![示例](pics/a.png)', src => '/api/file/relative?rel=' + encodeURIComponent(src));
    try {
      const img = wy.editor.view.dom.querySelector('img');
      expect(img?.getAttribute('src')).toBe('/api/file/relative?rel=pics%2Fa.png');
      expect(wy.getMarkdown()).toBe('![示例](pics/a.png)\n');
    } finally {
      wy.destroy();
    }
  });

  it('Mermaid 图表载入为原子节点，保存时保留原始围栏', () => {
    const source = '```mermaid\nflowchart LR\n  subgraph A\n    A --> B\n  end\nend\n```\n';
    const { host, wy } = mount(source);
    try {
      expect(wy.editor.state.doc.firstChild?.type.name).toBe('mermaid');
      expect(wy.editor.state.doc.firstChild?.attrs.code).toBe('flowchart LR\n  subgraph A\n    A --> B\n  end\nend\n');
      expect(host.querySelector('.mermaid-block')).not.toBeNull();
      expect(wy.getMarkdown()).toBe(source);
      expect(isWysiwygStable(source)).toBe(true);
    } finally {
      wy.destroy();
    }
  });

  it('无法解析的远程图片去除显示地址但保留节点', () => {
    const { wy } = mount('![远程](https://example.com/a.png)', () => '');
    try {
      const img = wy.editor.view.dom.querySelector('img');
      expect(img?.getAttribute('src')).toBeNull();
      expect(wy.getMarkdown()).toBe('![远程](https://example.com/a.png)\n');
    } finally {
      wy.destroy();
    }
  });

  it('setMarkdown 会重置未保存状态与撤销历史起点', () => {
    const { wy } = mount('第一版\n');
    try {
      wy.editor.commands.setTextSelection(1);
      wy.editor.commands.insertContent('改');
      expect(wy.hasChanges()).toBe(true);
      wy.setMarkdown('第二版\n');
      expect(wy.hasChanges()).toBe(false);
      expect(wy.getMarkdown()).toBe('第二版\n');
    } finally {
      wy.destroy();
    }
  });

  it('源码启发式兜底拦下无法保真的结构', () => {
    expect(isWysiwygStable('# 正常\n\n段落\n')).toBe(true);
    expect(wysiwygFallbackReason('# 正常\n\n段落\n')).toBe('');
    // 引用式链接定义不进入文档，往返后必然丢失。
    expect(wysiwygFallbackReason('[文字][ref]\n\n[ref]: https://example.com\n')).toBe('reference_links');
    expect(wysiwygFallbackReason('---\ntitle: x\n---\n\n正文\n')).toBe('frontmatter');
    expect(wysiwygFallbackReason('正文\n', 'page.mdx')).toBe('mdx');
    expect(wysiwygFallbackReason('脚注[^1]\n\n[^1]: 说明\n')).toBe('footnotes');
    expect(wysiwygFallbackReason('按键 <kbd>Ctrl</kbd> 保存\n')).toBe('inline_html');
    expect(wysiwygFallbackReason('普通段落里写 <br> 与表格 <table>\n')).toBe('inline_html');
    // 行首块级 HTML 由 rawHtmlBlock 原样保留，允许进入所见即所得。
    expect(wysiwygFallbackReason('<p align="center">\n  <img src="a.png">\n</p>\n')).toBe('');
    // 代码块里的示例不会触发启发式。
    expect(wysiwygFallbackReason('```md\n---\ntitle: x\n---\n[ref]: https://example.com\n```\n')).toBe('');
    expect(wysiwygFallbackReason('# 大文件\n\n' + '段落内容'.repeat(30000))).toBe('too_large');
  });
});
