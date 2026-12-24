import { describe, expect, it, beforeEach } from 'vitest';
import {
  decodeRawHtmlB64,
  editorJsonToMarkdown,
  encodeRawHtml,
  isAllowedImage,
  matchSourceBlocks,
  markdownToCleanHtml,
  markdownToEditorHtml,
  renderRawHtmlPreview,
} from '../markdown';

function parseFragment(html: string): DocumentFragment {
  const template = document.createElement('template');
  template.innerHTML = html;
  return template.content;
}

beforeEach(() => {
  (globalThis as { katex?: unknown }).katex = {
    renderToString: (tex: string, opts: { displayMode?: boolean }) =>
      `<span class="katex-stub" data-display="${opts.displayMode ? '1' : '0'}">${tex}</span>`,
  };
});

describe('base64 原始 HTML 编解码', () => {
  it('保留中文、换行和引号尖括号', () => {
    const raw = '<details open><summary>标题\n"引号"</summary>\n内容 & <em>斜体</em></details>';
    expect(decodeRawHtmlB64(encodeRawHtml(raw))).toBe(raw);
  });

  it('非法 base64 返回空串', () => {
    expect(decodeRawHtmlB64('不是base64!')).toBe('');
  });
});

describe('Markdown → 编辑器 HTML', () => {
  it('转换常见语法为语义节点', () => {
    const html = markdownToEditorHtml([
      '# 标题',
      '',
      '- 项目',
      '',
      '## 任务',
      '',
      '- [x] 完成',
      '- [ ] 未完成',
      '',
      '> [!TIP]',
      '> 提示内容',
      '',
      '| 甲 | 乙 |',
      '| --- | --- |',
      '| 1 | 2 |',
      '',
      '行内 $x^2$ 与块级：',
      '',
      '$$',
      'E = mc^2',
      '$$',
      '',
      '<details><summary>详情</summary>内容</details>',
    ].join('\n'));
    const root = parseFragment(html);
    expect(root.querySelector('h1')?.textContent).toBe('标题');
    expect(root.querySelector('ul[data-type="taskList"]')).not.toBeNull();
    expect(root.querySelector('li[data-checked="true"]')?.textContent).toContain('完成');
    expect(root.querySelector('[data-type="callout"]')?.getAttribute('data-kind')).toBe('tip');
    expect(root.querySelector('table')).not.toBeNull();
    expect(root.querySelector('[data-type="math-inline"]')?.getAttribute('data-latex')).toBe('x^2');
    expect(root.querySelector('[data-type="math-block"]')?.getAttribute('data-latex')).toBe('E = mc^2');
    expect(root.querySelector('[data-type="raw-html-block"]')?.getAttribute('data-raw-b64')).toBeTruthy();
  });

  it('代码与行内代码里的美元符号不会识别成公式', () => {
    const root = parseFragment(markdownToEditorHtml('价格 `$5` 与 $x$\n\n```\n$a$\n```'));
    expect(root.querySelectorAll('[data-type="math-inline"]').length).toBe(1);
    expect(root.querySelector('[data-type="math-block"]')).toBeNull();
  });

  it('括号公式与多行不等式按完整公式解析', () => {
    const latex = '0\n<x\n<1';
    const md = '\\[\n' + latex + '\n\\]';
    expect(parseFragment(markdownToEditorHtml(md)).querySelector('[data-latex]')?.getAttribute('data-latex')).toBe(latex);
  });

  it('未闭合方括号遇到单行公式就停止查找结束符', () => {
    const root = parseFragment(markdownToEditorHtml('\\[\n正文\n\n\\[x\\]\n\n后文\n\\]'));
    expect([...root.querySelectorAll('[data-latex]')].map(el => el.getAttribute('data-latex'))).toEqual(['x']);
    expect(root.textContent).toContain('正文');
    expect(root.textContent).toContain('后文');
  });

  it('行内原始 HTML 除 br 外会被安全转义', () => {
    const root = parseFragment(markdownToEditorHtml('甲 <span onclick="x">乙</span> 丙<br>丁'));
    expect(root.querySelector('span')).toBeNull();
    expect(root.querySelector('br')).not.toBeNull();
    expect(root.textContent).toContain('<span onclick="x">乙</span>');
  });

  it('Mermaid 围栏转成保留源码的占位块，其他代码围栏不受影响', () => {
    const root = parseFragment(markdownToEditorHtml([
      '```mermaid',
      'flowchart LR',
      '  A --> B',
      '```',
      '',
      '```js',
      'const a = 1;',
      '```',
    ].join('\n')));
    const mermaid = root.querySelector('[data-type="mermaid"]');
    expect(decodeRawHtmlB64(mermaid?.getAttribute('data-mermaid-b64') || '')).toBe('flowchart LR\n  A --> B\n');
    expect(root.querySelector('pre code.language-js')?.textContent).toContain('const a = 1;');
  });

  it('Mermaid 源码块能与编辑节点按行号对应', () => {
    const markdown = '# 标题\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n正文\n';
    const doc = {
      type: 'doc',
      content: [
        { type: 'heading', attrs: { level: 1 }, content: [{ type: 'text', text: '标题' }] },
        { type: 'mermaid', attrs: { code: 'flowchart LR\n  A --> B\n' } },
        { type: 'paragraph', content: [{ type: 'text', text: '正文' }] },
      ],
    };
    const blocks = matchSourceBlocks(markdown, doc);
    expect(blocks).toContainEqual({ index: 1, line: 2 });
  });
});

describe('纯净预览 HTML', () => {
  it('渲染公式、任务列表、Callout 和消毒后的原始 HTML', () => {
    const md = [
      '# 标题',
      '',
      '- [x] 完成',
      '- [ ] 未完成',
      '',
      '> [!NOTE]',
      '> 说明',
      '',
      '公式 $x^2$',
      '',
      '$$',
      'a+b',
      '$$',
      '',
      '<details><summary>详情</summary>甲\n乙</details>',
      '',
      '<script>alert(1)</script>',
    ].join('\n');
    const html = markdownToCleanHtml(md, { renderMath: true, softLineBreaks: false, upgradeTasks: true });
    const root = parseFragment(html);
    expect(root.querySelector('.katex-stub')?.textContent).toBe('x^2');
    expect(root.querySelector('.katex-stub[data-display="1"]')?.textContent).toBe('a+b');
    expect(root.querySelector('.callout-box')?.getAttribute('data-kind')).toBe('note');
    expect(root.querySelector('details summary')?.textContent).toBe('详情');
    expect(root.querySelector('script')).toBeNull();
    expect(root.textContent).not.toContain('alert(1)');
  });

  it('显式开启 upgradeTasks 时才把任务列表升级为节点', () => {
    const md = '- [x] 复核\n- [ ] 复核';
    expect(markdownToCleanHtml(md)).not.toContain('data-type="taskList"');
    const upgraded = parseFragment(markdownToCleanHtml(md, { upgradeTasks: true }));
    expect(upgraded.querySelector('ul[data-type="taskList"]')).not.toBeNull();
    expect(upgraded.querySelector('li[data-checked="false"]')?.textContent).toBe('复核');
  });

  it('原始 HTML 预览允许 picture/source 的媒体与 srcset，并解析相对地址、拦截远程地址', () => {
    const raw = '<picture><source media="(prefers-color-scheme: dark)" srcset="a.png 1x, https://example.com/b.png 2x"><img src="a.png" alt="logo"></picture>';
    const html = renderRawHtmlPreview(raw, (src) => src === 'a.png' ? '/api/file/relative?rel=a.png' : '');
    expect(html).toContain('media="(prefers-color-scheme: dark)"');
    expect(html).toContain('srcset="/api/file/relative?rel=a.png 1x"');
    expect(html).not.toContain('https://example.com');
    expect(html).toContain('src="/api/file/relative?rel=a.png"');
  });

  it('原始 HTML 预览白名单拦截危险属性并保留 details 内 Markdown', () => {
    const html = renderRawHtmlPreview('<details open><summary>标题</summary>**正文**</details>');
    expect(html).toContain('<details');
    expect(html).toContain('<strong>正文</strong>');
    expect(renderRawHtmlPreview('<img src="x.png" onerror="alert(1)">')).not.toContain('onerror');
    expect(renderRawHtmlPreview('<a href="javascript:alert(1)">x</a>')).not.toContain('javascript:');
  });

  it('纯净预览把 Mermaid 占位块换成待渲染容器', () => {
    const root = parseFragment(markdownToCleanHtml('```mermaid\ngraph TD\n  A-->B\n```'));
    const block = root.querySelector('.mermaid-block');
    expect(block?.getAttribute('data-mermaid-source')).toBe('graph TD\n  A-->B\n');
    expect(block?.querySelector('.mermaid-loading')).not.toBeNull();
  });
});

describe('图片地址校验', () => {
  it('允许相对路径、https 与合法 data 图片，拒绝脚本与双斜线', () => {
    expect(isAllowedImage('a b.png')).toBe(true);
    expect(isAllowedImage('/Users/a/x.png')).toBe(true);
    expect(isAllowedImage('https://example.com/a.png')).toBe(true);
    expect(isAllowedImage('data:image/png;base64,AAAA')).toBe(true);
    expect(isAllowedImage('javascript:alert(1)')).toBe(false);
    expect(isAllowedImage('//host/a.png')).toBe(false);
    expect(isAllowedImage('file:///D:/Pics/A%23B.png')).toBe(true);
    expect(isAllowedImage('file://bad host/x.png')).toBe(false);
  });
});

describe('ProseMirror JSON → Markdown 序列化', () => {
  it('序列化标题、段落、列表、表格、代码、公式与原始 HTML', () => {
    const md = editorJsonToMarkdown({
      type: 'doc',
      content: [
        { type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: '标题' }] },
        { type: 'paragraph', content: [{ type: 'text', text: '正文 ' }, { type: 'text', text: '粗体', marks: [{ type: 'bold' }] }] },
        { type: 'bulletList', content: [{ type: 'listItem', content: [{ type: 'paragraph', content: [{ type: 'text', text: '项目' }] }] }] },
        { type: 'taskList', content: [{ type: 'taskItem', attrs: { checked: true }, content: [{ type: 'paragraph', content: [{ type: 'text', text: '完成' }] }] }] },
        { type: 'table', content: [
          { type: 'tableRow', content: [{ type: 'tableHeader', content: [{ type: 'paragraph', content: [{ type: 'text', text: '甲' }] }] }] },
          { type: 'tableRow', content: [{ type: 'tableCell', content: [{ type: 'paragraph', content: [{ type: 'text', text: '1' }] }] }] },
        ] },
        { type: 'codeBlock', attrs: { language: 'js' }, content: [{ type: 'text', text: 'const a = 1;\n' }] },
        { type: 'mermaid', attrs: { code: 'flowchart LR\n  A --> B\n' } },
        { type: 'mathBlock', attrs: { latex: 'E = mc^2' } },
        { type: 'rawHtmlBlock', attrs: { raw: '<details>原样</details>' } },
      ],
    });
    expect(md).toContain('## 标题');
    expect(md).toContain('正文 **粗体**');
    expect(md).toContain('- 项目');
    expect(md).toContain('- [x] 完成');
    expect(md).toContain('| 甲 |');
    expect(md).toContain('```js\nconst a = 1;\n```');
    expect(md).toContain('```mermaid\nflowchart LR\n  A --> B\n```');
    expect(md).toContain('$$\nE = mc^2\n$$');
    expect(md).toContain('<details>原样</details>');
  });

  it('行内公式保留首选界定符，块公式双美元冲突时改用方括号', () => {
    expect(editorJsonToMarkdown({ content: [{ type: 'paragraph', content: [{ type: 'mathInline', attrs: { delim: 'paren', latex: 'x+1' } }] }] }))
      .toBe('\\(x+1\\)\n');
    const latex = 'a\n$$\nb';
    expect(editorJsonToMarkdown({ content: [{ type: 'mathBlock', attrs: { latex } }] }).trim()).toBe('\\[\n' + latex + '\n\\]');
  });

  it('段落中的特殊符号与行首标记被正确转义', () => {
    const md = editorJsonToMarkdown({
      content: [
        { type: 'paragraph', content: [{ type: 'text', text: '# 不是标题' }] },
        { type: 'paragraph', content: [{ type: 'text', text: 'a *b* [c](d)' }] },
      ],
    });
    expect(md).toContain('\\# 不是标题');
    expect(md).toContain('a \\*b\\* \\[c\\](d)');
  });

  it('原始 HTML 块原样回写，空文档返回空串', () => {
    expect(editorJsonToMarkdown({ content: [] })).toBe('');
    const raw = '<div align="center">\n  <img src="a.png">\n</div>';
    expect(editorJsonToMarkdown({ content: [{ type: 'rawHtmlBlock', attrs: { raw } }] })).toBe(raw + '\n');
  });
});
