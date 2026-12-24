import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { JSDOM, VirtualConsole } from 'jsdom';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../../../..');
const htmlPath = resolve(root, 'plugins/markdown/index.html');
const mdBundle = readFileSync(resolve(root, 'plugins/vendor/wysiwyg/sonar-md.js'), 'utf8');
const editorBundle = readFileSync(resolve(root, 'plugins/vendor/wysiwyg/sonar-wysiwyg.js'), 'utf8');
const pluginHtml = readFileSync(htmlPath, 'utf8');
const inlineScript = pluginHtml.slice(pluginHtml.lastIndexOf('<script>') + '<script>'.length, pluginHtml.lastIndexOf('</script>'));

interface Harness {
  dom: JSDOM;
  saved: string[];
  toolbarSpecs: any[];
  dirtyStates: boolean[];
  openedExternal: string[];
  openedRelative: string[];
  themeHandlers: ((theme: string) => void)[];
  cm: any;
  cmCreated: string[];
  enterEdit(on: boolean): void;
  toolbar(id: string): void;
  wait(ms?: number): Promise<void>;
  close(): void;
}

async function boot(
  markdown: string,
  meta: Record<string, unknown> = {},
  opts: { failMermaidLoad?: boolean } = {},
): Promise<Harness> {
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', (err: unknown) => { console.error('[jsdom]', err); });
  virtualConsole.on('error', (...args: unknown[]) => { console.error('[console.error]', ...args); });
  const dom = new JSDOM(pluginHtml.replace(/<script[\s\S]*?<\/script>/g, ''), {
    url: 'http://127.0.0.1:43210/plugins/sonar.markdown/index.html',
    runScripts: 'outside-only',
    pretendToBeVisual: true,
    virtualConsole,
  });
  const win = dom.window as any;
  const saved: string[] = [];
  const toolbarSpecs: any[] = [];
  const dirtyStates: boolean[] = [];
  const openedExternal: string[] = [];
  const openedRelative: string[] = [];
  const themeHandlers: ((theme: string) => void)[] = [];
  const cmCreated: string[] = [];
  let cm: any = null;
  let editHandler: ((on: boolean) => void) | null = null;
  let toolbarHandler: ((id: string) => void) | null = null;
  let editModeFlag = false;
  let text = markdown;

  win.SonarEdit = {
    loadCodeMirror: async () => ({
      create(options: any) {
        cmCreated.push(options.doc);
        cm = {
          options,
          doc: options.doc,
          getValue() { return this.doc; },
          setValue(v: string) { this.doc = v; options.onChange(v); },
          setWrap() {},
          focus() {},
          destroy() {},
        };
        return cm;
      },
    }),
    editBlockedLabel: () => 'blocked',
    showConflictDialog: () => {},
  };
  win.katex = {
    renderToString: (tex: string, opts: { displayMode?: boolean }) =>
      '<span class="katex-stub" data-display="' + (opts && opts.displayMode ? '1' : '0') + '">' + tex + '</span>',
    render: (tex: string, el: HTMLElement) => { el.textContent = tex; },
  };
  win.hljs = {
    getLanguage: () => true,
    highlight: (code: string) => ({ value: code.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;') }),
    highlightAuto: (code: string) => ({ value: code.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;') }),
  };
  const renderMermaidStub = async (source: string, opts: { theme?: string }) => source.includes('INVALID')
    ? { svg: '', error: 'Parse error' }
    : {
      svg: '<svg data-mermaid-stub="1" data-theme="' + (opts && opts.theme ? opts.theme : '') + '"><text>' +
        source.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;') + '</text></svg>',
      error: '',
    };
  if (opts.failMermaidLoad) {
    const head = win.document.head;
    const append = head.appendChild.bind(head);
    head.appendChild = ((node: Node) => {
      if (node instanceof win.HTMLScriptElement) {
        const script = node as HTMLScriptElement;
        if (!script.src.includes('sonar-mermaid.js')) return append(node);
        win.setTimeout(() => script.onerror?.(new win.Event('error')), 0);
        return node;
      }
      return append(node);
    }) as typeof head.appendChild;
  }
  if (!opts.failMermaidLoad) win.SonarMermaid = { render: renderMermaidStub };
  win.sonar = {
    theme: 'dark',
    t: (key: string) => key,
    setToolbar: async (spec: any) => { toolbarSpecs.push(spec); return {}; },
    setToolbarState: async () => ({}),
    setDirty: (v: boolean) => { dirtyStates.push(v); win.sonar.dirty = v; },
    setEditable: async () => ({}),
    getMeta: async () => ({
      name: 'guide.md', ext: '.md', editMaxBytes: 4 * 1024 * 1024, modTimeUnix: 1700000000,
      editEnabled: false, theme: win.sonar.theme, lang: 'zh-CN',
      ...meta,
      ...(meta.theme ? { theme: String(meta.theme) } : {}),
    }),
    readText: async () => ({
      text, editable: true, editBlockReason: '', editMaxBytes: 4 * 1024 * 1024,
      truncated: false, isBinary: false, encoding: 'UTF-8', eol: 'lf', bom: false,
      loadedBytes: text.length, totalSize: text.length, canLoadMore: false,
    }),
    saveText: async (next: string) => { saved.push(next); text = next; return { ok: true, modTimeUnix: 1700000001 }; },
    onLangChange: () => {},
    onThemeChange: (fn: (theme: string) => void) => { themeHandlers.push(fn); },
    onToolbarAction: (fn: any) => { toolbarHandler = fn; },
    onEditModeChange: (fn: any) => { editHandler = fn; },
    isEditMode: () => editModeFlag,
    relativeURL: (rel: string) => '/api/file/relative?rel=' + encodeURIComponent(rel),
    icon: () => '<svg></svg>',
    fmtSize: (n: number) => n + ' B',
    openExternal: (url: string) => { openedExternal.push(url); },
    openRelative: (href: string) => { openedRelative.push(href); },
    copyText: async () => {},
  };
  if (win.SonarMermaid) {
    win.SonarMermaid.runtime = {
      initialize() {},
      render: async (_id: string, source: string) => {
        const result = await renderMermaidStub(source, { theme: win.sonar.theme });
        if (result.error) throw new Error(result.error);
        return { svg: result.svg };
      },
    };
  }
  try {
    win.eval(mdBundle + '\n;window.SonarMarkdown = SonarMarkdown;');
    win.eval(editorBundle + '\n;window.SonarWysiwyg = SonarWysiwyg;');
    win.eval(inlineScript);
  } catch (err) { console.error('[eval error]', err); throw err; }
  const wait = (ms = 30) => new Promise<void>(r => setTimeout(r, ms));
  await wait(40);
  return {
    dom, saved, toolbarSpecs, dirtyStates, openedExternal, openedRelative, themeHandlers, get cm() { return cm; }, cmCreated,
    enterEdit(on: boolean) { editModeFlag = on; editHandler?.(on); },
    toolbar(id: string) { toolbarHandler?.(id); },
    wait,
    close() { dom.window.close(); },
  };
}

const DOC = [
  '# 标题',
  '',
  '正文 **粗体** 与 $x^2$ 公式。',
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
  '```js',
  'const a = 1;',
  '```',
  '',
  '<details><summary>详情</summary>正文</details>',
  '',
  '![本地](pics/a.png)',
  '',
  '![远程](https://example.com/a.png)',
  '',
].join('\n');

describe('Markdown 插件集成', () => {
  it('只读预览使用统一管线渲染公式、任务列表、Callout、表格、代码块与安全图片', async () => {
    const h = await boot(DOC);
    try {
      const doc = h.dom.window.document.getElementById('doc')!;
      expect(doc.querySelector('h1')?.textContent).toBe('标题');
      expect(doc.querySelector('ul[data-type="taskList"]')).not.toBeNull();
      expect(doc.querySelectorAll('li[data-type="taskItem"] input[type="checkbox"]').length).toBe(2);
      expect((doc.querySelector('li[data-checked="true"] input') as HTMLInputElement).checked).toBe(true);
      expect(doc.querySelector('.callout-box')?.getAttribute('data-kind')).toBe('tip');
      expect(doc.querySelector('.katex-stub')?.textContent).toBe('x^2');
      expect(doc.querySelector('.table-scroll table')).not.toBeNull();
      expect(doc.querySelector('.code-block .code-head')?.textContent).toContain('js');
      expect(doc.querySelector('.code-block .code-copy')).not.toBeNull();
      expect(doc.querySelector('details summary')?.textContent).toBe('详情');
      const local = doc.querySelector('img[alt="本地"]');
      expect(local?.getAttribute('src')).toBe('/api/file/relative?rel=pics%2Fa.png');
      expect(doc.querySelector('img[alt="远程"]')).toBeNull();
      expect(doc.querySelector('.sonar-badge')?.textContent).toContain('远程');
      expect(h.dom.window.document.querySelectorAll('.toc-item').length).toBe(1);
      expect(h.toolbarSpecs[h.toolbarSpecs.length - 1].primary.map((i: any) => i.id)).toEqual(['outline']);
    } finally {
      h.close();
    }
  });

  it('进入编辑默认挂载所见即所得编辑器，并可切换源码模式与保存', async () => {
    const h = await boot(DOC);
    try {
      h.enterEdit(true);
      await h.wait(80);
      const d = h.dom.window.document;
      expect(d.getElementById('wyHost')?.classList.contains('active')).toBe(true);
      expect(d.querySelector('#wyEditor .ProseMirror')?.textContent).toContain('正文');
      expect(d.querySelector('#wyEditor .ProseMirror')?.classList.contains('wy-prosemirror')).toBe(true);
      let primary = h.toolbarSpecs[h.toolbarSpecs.length - 1].primary;
      expect(primary.map((i: any) => i.id)).toEqual(['save', 'source']);
      expect(h.dirtyStates[h.dirtyStates.length - 1]).toBe(false);
      expect(primary.find((i: any) => i.id === 'source').active).toBe(false);

      h.toolbar('source');
      await h.wait(60);
      expect(d.getElementById('editorHost')?.classList.contains('active')).toBe(true);
      expect(d.getElementById('wyHost')?.classList.contains('active')).toBe(false);
      expect(h.cmCreated.length).toBe(1);
      expect(h.cmCreated[0]).toBe(h.saved[0] ?? DOC);
      primary = h.toolbarSpecs[h.toolbarSpecs.length - 1].primary;
      expect(primary.map((i: any) => i.id)).toEqual(['save', 'source', 'wrap']);
      expect(primary.find((i: any) => i.id === 'source').active).toBe(true);

      h.cm.setValue('# 改过的标题\n\n新的 **源码** 内容\n');
      expect(h.dirtyStates[h.dirtyStates.length - 1]).toBe(true);
      h.toolbar('save');
      await h.wait(40);
      expect(h.saved[h.saved.length - 1]).toBe('# 改过的标题\n\n新的 **源码** 内容\n');
      expect(h.dirtyStates[h.dirtyStates.length - 1]).toBe(false);

      h.toolbar('source');
      await h.wait(80);
      expect(d.getElementById('wyHost')?.classList.contains('active')).toBe(true);
      expect(d.querySelector('#wyEditor .ProseMirror')?.textContent).toContain('改过的标题');
    } finally {
      h.close();
    }
  });

  it('frontmatter 文档进入编辑时自动退回源码并提示原因', async () => {
    const h = await boot('---\ntitle: x\n---\n\n正文\n');
    try {
      h.enterEdit(true);
      await h.wait(80);
      const d = h.dom.window.document;
      expect(d.getElementById('editorHost')?.classList.contains('active')).toBe(true);
      expect(d.getElementById('wyHost')?.classList.contains('active')).toBe(false);
      const spec = h.toolbarSpecs[h.toolbarSpecs.length - 1];
      expect(spec.primary.map((i: any) => i.id)).toEqual(['save', 'wrap']);
      expect(spec.meta).toContain('wysiwygFallbackFrontmatter');
      expect(h.cmCreated[0]).toBe('---\ntitle: x\n---\n\n正文\n');
    } finally {
      h.close();
    }
  });

  it('未编辑离开编辑模式不重写原文，编辑后离开同步到预览', async () => {
    const h = await boot('# 标题\n\n正文\n');
    try {
      h.enterEdit(true);
      await h.wait(80);
      h.enterEdit(false);
      await h.wait(40);
      expect(h.saved).toEqual([]);
      expect(h.dom.window.document.getElementById('wyHost')?.classList.contains('active')).toBe(false);
      expect(h.dom.window.document.querySelector('#doc h1')?.textContent).toBe('标题');
    } finally {
      h.close();
    }
  });

  it('Mermaid 围栏在只读预览渲染为 SVG，并随主题重新渲染', async () => {
    const h = await boot('```mermaid\nflowchart LR\n  A --> B\n```\n');
    try {
      const doc = h.dom.window.document;
      await h.wait(80);
      expect(doc.querySelector('.mermaid-block svg[data-mermaid-stub="1"]')?.getAttribute('data-theme')).toBe('dark');
      expect(doc.querySelector('.mermaid-block')?.textContent).toContain('flowchart LR');
      expect(h.themeHandlers.length).toBe(1);
      (h.dom.window as any).sonar.theme = 'light';
      h.themeHandlers[0]('light');
      await h.wait(80);
      expect(doc.querySelector('.mermaid-block svg[data-mermaid-stub="1"]')?.getAttribute('data-theme')).toBe('light');
    } finally {
      h.close();
    }
  });

  it('Mermaid 懒加载失败时显示错误与源码，不影响文档其余内容', async () => {
    const h = await boot('# 标题\n\n```mermaid\nflowchart LR\n  A --> B\n```\n\n正文\n', {}, { failMermaidLoad: true });
    try {
      const d = h.dom.window.document;
      await h.wait(80);
      const block = d.querySelector('#doc .mermaid-block');
      expect(block?.querySelector('.mermaid-error-head')?.textContent).toContain('failed to load mermaid bundle');
      expect(block?.querySelector('pre code')?.textContent).toContain('flowchart LR');
      expect(d.getElementById('doc')?.querySelector('h1')?.textContent).toBe('标题');
      expect(d.getElementById('doc')?.textContent).toContain('正文');
    } finally {
      h.close();
    }
  });

  it('Mermaid 语法错误回退到提示与可选源码，编辑模式与源码模式保留围栏', async () => {
    const source = '```mermaid\nflowchart LR\n  INVALID --> B\n```\n';
    const h = await boot(source);
    try {
      const d = h.dom.window.document;
      await h.wait(80);
      const docBlock = d.querySelector('#doc .mermaid-block');
      expect(docBlock?.querySelector('.mermaid-error-head')?.textContent).toContain('Parse error');
      expect(docBlock?.querySelector('pre code')?.textContent).toContain('INVALID --> B');

      h.enterEdit(true);
      await h.wait(120);
      const editorBlock = d.querySelector('#wyEditor .mermaid-block');
      expect(editorBlock?.querySelector('.mermaid-error-head')?.textContent).toContain('Parse error');
      expect(editorBlock?.querySelector('pre code')?.textContent).toContain('INVALID --> B');

      h.toolbar('source');
      await h.wait(80);
      expect(h.cmCreated[0]).toBe(source);

      h.toolbar('source');
      await h.wait(120);
      expect(d.querySelector('#wyEditor .ProseMirror')?.textContent).not.toContain('```mermaid');

      h.enterEdit(false);
      await h.wait(80);
      expect(d.querySelector('#doc .mermaid-error-head')?.textContent).toContain('Parse error');
    } finally {
      h.close();
    }
  });

  it('编辑模式内切换主题会重新渲染 Mermaid', async () => {
    const h = await boot('```mermaid\nflowchart LR\n  A --> B\n```\n');
    try {
      const d = h.dom.window.document;
      h.enterEdit(true);
      await h.wait(120);
      expect(d.querySelector('#wyEditor .mermaid-block svg[data-mermaid-stub="1"]')?.getAttribute('data-theme')).toBe('dark');
      (h.dom.window as any).sonar.theme = 'light';
      h.themeHandlers[0]('light');
      await h.wait(120);
      expect(d.querySelector('#wyEditor .mermaid-block svg[data-mermaid-stub="1"]')?.getAttribute('data-theme')).toBe('light');
    } finally {
      h.close();
    }
  });
});
