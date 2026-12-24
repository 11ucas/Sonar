// 所见即所得 Markdown 编辑器工厂（移植并裁剪自 Blue Editor，MIT）

import { createDocument, Editor, getSchema, mergeAttributes } from '@tiptap/core';
import type { Node as PMNode } from '@tiptap/pm/model';
import { EditorState, Selection } from '@tiptap/pm/state';
import StarterKit from '@tiptap/starter-kit';
import Link, { isAllowedUri as defaultLinkIsAllowedUri } from '@tiptap/extension-link';
import Placeholder from '@tiptap/extension-placeholder';
import Table from '@tiptap/extension-table';
import TableRow from '@tiptap/extension-table-row';
import TableCell from '@tiptap/extension-table-cell';
import TableHeader from '@tiptap/extension-table-header';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import {
  Callout,
  EnhancedCodeBlock,
  LineBreakDisplay,
  MathBlock,
  MathInline,
  MermaidBlock,
  RawHtmlBlock,
  ResizableImage,
  SmartClipboard,
  refreshEditorImages,
  type RawHtmlEdit,
} from './extensions';
import { SlashMenuController } from './slash';
import { BubbleToolbarController, TableToolbarController } from './table-bar';
import { mdApi } from './md-api';

export interface WysiwygOptions {
  /** 可编辑区域挂载点 */
  element: HTMLElement;
  resolveImageSrc?: (src: string) => string;
  onOpenLink?: (href: string) => void;
  onToast?: (message: string) => void;
  onChange?: () => void;
  onSelectionChange?: () => void;
}

export interface HeadingItem {
  level: number;
  text: string;
  pos: number;
}

export interface WysiwygInstance {
  editor: Editor;
  setMarkdown(markdown: string): void;
  getMarkdown(): string;
  hasChanges(): boolean;
  markClean(): void;
  getHeadings(): HeadingItem[];
  focus(): void;
  refreshMermaid(): void;
  destroy(): void;
}

const LINK_TITLE = 'Ctrl/Cmd + 点击打开链接';
const SOFT_BREAKS = () => false;

function textAttribute(name: string) {
  return { default: null, parseHTML: (element: HTMLElement) => element.getAttribute(name) };
}

function buildExtensions(resolveImageSrc?: (src: string) => string, hooks: {
  edits?: Set<RawHtmlEdit>;
  onEditChange?: () => void;
  onOpenLink?: (href: string) => void;
} = {}) {
  return [
    StarterKit.configure({ codeBlock: false }),
    EnhancedCodeBlock,
    Link.extend({
      addOptions() {
        return {
          ...this.parent?.(),
          // 去掉默认的 target="_blank"，点击文档链接交给宿主判断如何打开
          HTMLAttributes: { target: null, rel: null, class: null },
        };
      },
      addAttributes() {
        const parent = this.parent?.() ?? {};
        const { target: _target, rel: _rel, class: _class, ...rest } = parent as Record<string, unknown>;
        return { ...rest, title: textAttribute('title') };
      },
      renderHTML({ HTMLAttributes }) {
        const attrs: Record<string, unknown> = { ...HTMLAttributes };
        const href = String(attrs.href ?? '');
        const allowed = this.options.isAllowedUri(href, {
          defaultValidate: url => !!defaultLinkIsAllowedUri(url, this.options.protocols),
          protocols: this.options.protocols,
          defaultProtocol: this.options.defaultProtocol,
        });
        if (!allowed) attrs.href = '';
        else if (!attrs.title && href) attrs.title = LINK_TITLE;
        return ['a', mergeAttributes(this.options.HTMLAttributes, attrs), 0];
      },
    }).configure({
      openOnClick: false,
      autolink: true,
      isAllowedUri(url, { defaultValidate }) {
        if (!url || /[\x00-\x1f\x7f-\x9f]/.test(url)) return false;
        const trimmed = url.trim();
        const compact = trimmed.replace(/[\s\u180e\u2000-\u2029]/g, '');
        if (!compact) return false;
        if (trimmed.startsWith('//')) {
          if (!/^\/\/[^/?#\\\s]/.test(trimmed) || trimmed.includes('\\')) return false;
          try { return !!new URL('https:' + trimmed).hostname; }
          catch { return false; }
        }
        if (/^file:\/\//i.test(trimmed)) return compact.length > 7;
        if (/^[a-z]:[\\/]/i.test(trimmed)) return !trimmed.slice(2).includes(':');
        if (trimmed.startsWith('/')) return true;
        if (/^[^/?#]*:/.test(compact)) return defaultValidate(compact);
        return !/^[\\/]{2}/.test(compact);
      },
    }),
    Placeholder.configure({
      placeholder: '开始写作，或输入 / 快速插入标题、代码块、表格、公式与提示框…',
    }),
    Table.configure({ resizable: false, renderWrapper: true }),
    TableRow,
    TableHeader,
    TableCell,
    TaskList,
    TaskItem.configure({ nested: true }),
    ResizableImage.configure({
      inline: false,
      allowBase64: true,
      resolveImageSrc,
    }),
    MathInline,
    MathBlock,
    MermaidBlock.configure({ theme: () => (globalThis as { sonar?: { theme?: string } }).sonar?.theme || 'dark' }),
    LineBreakDisplay.configure({ getSoftLineBreaks: SOFT_BREAKS }),
    RawHtmlBlock.configure({
      getSoftLineBreaks: SOFT_BREAKS,
      resolveImageSrc,
      onOpenLink: hooks.onOpenLink,
      edits: hooks.edits,
      onEditChange: hooks.onEditChange,
    }),
    Callout,
    SmartClipboard,
  ];
}

// 语义指纹：只关心块结构与文本内容，忽略标记包裹顺序、实体写法等纯排版归一化。
function semanticFingerprint(doc: PMNode): string {
  const walk = (node: PMNode): string => {
    const attrs = Object.keys(node.attrs).length ? JSON.stringify(node.attrs) : '';
    if (node.isText) return 't' + JSON.stringify(node.text || '');
    if (node.isLeaf) return 'l' + node.type.name + attrs;
    if (node.isTextblock) {
      const parts: { marks: string; text: string }[] = [];
      const push = (marks: string, text: string) => {
        if (!text) return;
        const last = parts[parts.length - 1];
        if (last && last.marks === marks) last.text += text;
        else parts.push({ marks, text });
      };
      node.forEach((child) => {
        if (!child.isText) {
          push('', '[' + walk(child) + ']');
          return;
        }
        const marks = child.marks.map(m => m.type.name + (Object.keys(m.attrs).length ? JSON.stringify(m.attrs) : '')).sort().join(',');
        const text = child.text || '';
        if (!marks) {
          push('', text);
          return;
        }
        // Markdown 强调符号旁的空格会被规范化到标记外，指纹里同样把带标记的边缘空白视为无标记。
        const match = text.match(/^(\s*)([\s\S]*?)(\s*)$/);
        const lead = match?.[1] || '';
        const core = match?.[2] || '';
        const trail = match?.[3] || '';
        if (!core) {
          push('', text);
          return;
        }
        if (lead) push('', lead);
        push(marks, core);
        if (trail) push('', trail);
      });
      return 'b' + node.type.name + attrs + '{' + parts.map(p => p.marks + ':' + JSON.stringify(p.text)).join('|') + '}';
    }
    const children: string[] = [];
    node.forEach(child => { children.push(walk(child)); });
    return 'n' + node.type.name + attrs + '(' + children.join(',') + ')';
  };
  return walk(doc);
}

/**
 * 解析 → 序列化 → 再解析：
 * 1. 首次规范化前后语义（块结构、文本、公式/代码/图片等属性）保持一致；
 * 2. 再次往返结构不再变化（保存一次后稳定）。
 * 纯排版归一化（如加粗包裹链接时拆分文本节点）不会导致退回源码模式。
 */
export function isWysiwygStable(markdown: string): boolean {
  try {
    const api = mdApi();
    const schema = getSchema(buildExtensions());
    const first = createDocument(api.markdownToEditorHtml(markdown), schema);
    const normalized = api.editorJsonToMarkdown(first.toJSON());
    const second = createDocument(api.markdownToEditorHtml(normalized), schema);
    if (semanticFingerprint(first) !== semanticFingerprint(second)) return false;
    const again = api.editorJsonToMarkdown(second.toJSON());
    const third = createDocument(api.markdownToEditorHtml(again), schema);
    return semanticFingerprint(second) === semanticFingerprint(third);
  } catch {
    return false;
  }
}

const WYSIWYG_MAX_BYTES = 256 * 1024;

/**
 * 返回不适合进入所见即所得模式的原因；空串表示可以使用。
 * 原因码：mdx / frontmatter / too_large / reference_links / footnotes / inline_html / unstable
 */
export function wysiwygFallbackReason(markdown: string, fileName?: string): string {
  if (fileName && /\.mdx$/i.test(fileName)) return 'mdx';
  let bytes = markdown.length;
  try { bytes = new TextEncoder().encode(markdown).length; } catch { /* 保守按字符数估计 */ }
  if (bytes > WYSIWYG_MAX_BYTES) return 'too_large';
  const normalized = markdown.replace(/^\uFEFF/, '');
  if (/^(?:---|\+\+\+)[ \t]*\r?\n/.test(normalized)) return 'frontmatter';
  // 去掉围栏代码后再检查源码特征，避免文档里展示的示例触发回退。
  const prose = normalized.replace(/^ {0,3}(`{3,}|~{3,})[^\n]*\n[\s\S]*?^ {0,3}\1[ \t]*$/gm, '');
  if (/^ {0,3}\[(?!\^)[^\]]+\]:[ \t]*\S+/m.test(prose)) return 'reference_links';
  if (/\[\^[^\]]+\]/.test(prose)) return 'footnotes';
  if (mdApi().markdownHasInlineHtml(markdown)) return 'inline_html';
  return isWysiwygStable(markdown) ? '' : 'unstable';
}

export function createWysiwyg(opts: WysiwygOptions): WysiwygInstance {
  const api = mdApi();
  let suppressChange = false;
  const rawHtmlEdits = new Set<RawHtmlEdit>();

  const slashEl = document.createElement('div');
  slashEl.className = 'wy-slash-menu hidden';
  slashEl.setAttribute('role', 'listbox');
  slashEl.setAttribute('aria-label', '插入块');
  const tableBarEl = document.createElement('div');
  tableBarEl.className = 'wy-table-bar hidden';
  const bubbleEl = document.createElement('div');
  bubbleEl.className = 'wy-bubble-bar hidden';
  document.body.append(slashEl, tableBarEl, bubbleEl);

  let slashCtrl!: SlashMenuController;
  let tableCtrl!: TableToolbarController;
  let bubbleCtrl!: BubbleToolbarController;

  function openLink(href: string) {
    if (!href) return;
    if (href.startsWith('#')) {
      const decoded = decodeHeadingId(href.slice(1));
      const headings = [...editor.view.dom.querySelectorAll<HTMLElement>('h1,h2,h3,h4,h5,h6')];
      const target = headings.find(h => (h.textContent || '').trim().toLowerCase() === decoded.toLowerCase());
      target?.scrollIntoView({ behavior: 'smooth', block: 'start' });
      return;
    }
    opts.onOpenLink?.(href.startsWith('//') ? 'https:' + href : href);
  }

  function decodeHeadingId(raw: string) {
    try { return decodeURIComponent(raw); } catch { return raw; }
  }

  const editor = new Editor({
    element: opts.element,
    extensions: buildExtensions(opts.resolveImageSrc, {
      edits: rawHtmlEdits,
      onEditChange: opts.onChange,
      onOpenLink: openLink,
    }),
    editorProps: {
      attributes: { class: 'wy-prosemirror', spellcheck: 'false' },
      handleDOMEvents: {
        mousedown(_view, event) {
          if (event.button !== 1 && !((event.ctrlKey || event.metaKey) && event.button === 0)) return false;
          const a = (event.target as HTMLElement | null)?.closest?.('a');
          if (!a?.getAttribute('href')) return false;
          event.preventDefault();
          return true;
        },
        click(_view, event) {
          const a = (event.target as HTMLElement | null)?.closest?.('a');
          if (!a) return false;
          const href = a.getAttribute('href') || '';
          event.preventDefault();
          if (!href) return false;
          if (event.ctrlKey || event.metaKey) {
            openLink(href);
            return true;
          }
          return false;
        },
        auxclick(_view, event) {
          if (event.button !== 1) return false;
          const a = (event.target as HTMLElement | null)?.closest?.('a');
          if (!a) return false;
          event.preventDefault();
          const href = a.getAttribute('href') || '';
          if (href) openLink(href);
          return true;
        },
      },
      handleKeyDown(_view, event) {
        if (event.isComposing || event.keyCode === 229) return false;
        if (slashCtrl?.handleKeyDown(event)) return true;
        if (event.key === 'Tab' && editor.isActive('codeBlock')) {
          event.preventDefault();
          editor.commands.insertContent('  ');
          return true;
        }
        return false;
      },
      handleClick(_view, _pos, event) {
        const target = event.target as HTMLElement | null;
        const a = target?.closest('a');
        if (a && (event.ctrlKey || event.metaKey)) {
          event.preventDefault();
          const href = a.getAttribute('href') || '';
          if (href) openLink(href);
          return true;
        }
        return false;
      },
      handlePaste(_view, event) {
        const files = [...(event.clipboardData?.files || [])].filter(f => f.type.startsWith('image/'));
        if (files.length) {
          event.preventDefault();
          opts.onToast?.('暂不支持粘贴图片，请将图片保存到文档目录后用 Markdown 引用');
          return true;
        }
        return false;
      },
      handleDrop(_view, event) {
        const files = [...(event.dataTransfer?.files || [])].filter(f => f.type.startsWith('image/'));
        if (files.length) {
          event.preventDefault();
          opts.onToast?.('暂不支持拖入图片，请将图片保存到文档目录后用 Markdown 引用');
          return true;
        }
        return false;
      },
    },
    onUpdate({ editor: ed }) {
      if (suppressChange) return;
      slashCtrl?.update();
      tableCtrl?.update();
      bubbleCtrl?.update();
      opts.onChange?.();
    },
    onSelectionUpdate() {
      slashCtrl?.update();
      tableCtrl?.update();
      bubbleCtrl?.update();
      opts.onSelectionChange?.();
    },
    onBlur() {
      setTimeout(() => {
        slashCtrl?.close();
        if (!bubbleEl.contains(document.activeElement)) bubbleCtrl?.hide();
      }, 160);
    },
  });

  slashCtrl = new SlashMenuController(slashEl, editor);
  tableCtrl = new TableToolbarController(tableBarEl, editor);
  bubbleCtrl = new BubbleToolbarController(bubbleEl, editor, { onOpenLink: openLink });

  let savedDoc: PMNode = editor.state.doc;

  function resetView(doc: PMNode) {
    const fresh = EditorState.create({ doc, selection: Selection.atStart(doc), plugins: editor.state.plugins });
    editor.view.updateState(fresh);
    // 切稿后清掉浏览器残留的旧选区，避免高亮带到新文档
    const domSel = !editor.view.hasFocus() ? window.getSelection() : null;
    if (domSel && domSel.rangeCount > 0 && !domSel.isCollapsed
      && (editor.view.dom.contains(domSel.anchorNode) || editor.view.dom.contains(domSel.focusNode))) {
      domSel.removeAllRanges();
    }
  }

  function hideTools() {
    bubbleCtrl.hide();
    tableCtrl.hide();
    slashCtrl.close();
  }

  function setMarkdown(markdown: string) {
    const html = api.markdownToEditorHtml(markdown || '');
    const parsed = createDocument(html, editor.schema);
    suppressChange = true;
    try {
      for (const edit of rawHtmlEdits) edit.cancel();
      rawHtmlEdits.clear();
      resetView(parsed);
      refreshEditorImages(editor.view.dom, opts.resolveImageSrc);
      savedDoc = editor.state.doc;
    } finally {
      suppressChange = false;
    }
    hideTools();
  }

  setMarkdown('');

  return {
    editor,
    setMarkdown,
    getMarkdown() {
      // 原始 HTML 块正在源码编辑时，先提交未确认的文本，避免保存丢失。
      for (const edit of [...rawHtmlEdits]) {
        if (edit.hasChanges()) edit.commit();
      }
      return api.editorJsonToMarkdown(editor.getJSON());
    },
    hasChanges() {
      return !editor.state.doc.eq(savedDoc) || [...rawHtmlEdits].some(edit => edit.hasChanges());
    },
    markClean() {
      savedDoc = editor.state.doc;
    },
    getHeadings(): HeadingItem[] {
      const out: HeadingItem[] = [];
      editor.state.doc.descendants((node, pos) => {
        if (node.type.name === 'heading') {
          const text = node.textBetween(0, node.content.size, ' ', leaf => leaf.type.name === 'hardBreak' ? ' ' : '')
            .replace(/\s+/g, ' ').trim();
          if (text) out.push({ level: Number(node.attrs.level || 1), text, pos });
        }
      });
      return out;
    },
    focus() {
      editor.commands.focus();
    },
    refreshMermaid() {
      if (editor.isDestroyed) return;
      editor.view.dom.querySelectorAll<HTMLElement>('.mermaid-block').forEach((el) => el.refreshMermaid?.());
    },
    destroy() {
      for (const edit of rawHtmlEdits) edit.cancel();
      rawHtmlEdits.clear();
      hideTools();
      tableCtrl.destroy();
      bubbleCtrl.destroy();
      slashEl.remove();
      tableBarEl.remove();
      bubbleEl.remove();
      editor.destroy();
    },
  };
}
